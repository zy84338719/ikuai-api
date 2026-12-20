package service

import (
	"context"
	"encoding/json"

	ikuaiapi "github.com/zy84338719/ikuai-api"
)

// Re-exported sentinels so callers using service.DockerService / service.VMService
// can match failures with errors.Is without importing the parent package twice.
var (
	ErrResourceInUse = ikuaiapi.ErrResourceInUse
	ErrNotFound      = ikuaiapi.ErrNotFound
)

// ActionCaller invokes a root POST /Action/call RPC on an iKuai 4.0 router
// (used by Docker and QEMU/KVM Virtual Machine services). Both direct
// *ikuaiapi.ActionClient instances and cross-network Agent proxies satisfy it.
type ActionCaller interface {
	CallAction(ctx context.Context, funcName, action string, param any) (json.RawMessage, error)
}

// ActionCallerFunc adapts a plain function to the ActionCaller interface.
type ActionCallerFunc func(ctx context.Context, funcName, action string, param any) (json.RawMessage, error)

// CallAction implements ActionCaller.
func (f ActionCallerFunc) CallAction(ctx context.Context, funcName, action string, param any) (json.RawMessage, error) {
	return f(ctx, funcName, action, param)
}

// ActionAPI groups root /Action/call services (Docker and Virtual Machine)
// behind any ActionCaller, supporting both direct *ikuaiapi.ActionClient
// connections and cross-network Agent proxies.
type ActionAPI struct {
	caller ActionCaller
}

// NewActionAPI creates an ActionAPI backed by caller.
func NewActionAPI(caller ActionCaller) *ActionAPI {
	return &ActionAPI{caller: caller}
}

// Docker returns a typed DockerService sharing this ActionCaller.
func (a *ActionAPI) Docker(opts ...DockerServiceOption) *DockerService {
	if a == nil {
		return nil
	}
	return NewDockerService(a.caller, opts...)
}

// VM returns a typed VMService sharing this ActionCaller.
func (a *ActionAPI) VM(opts ...VMServiceOption) *VMService {
	if a == nil {
		return nil
	}
	return NewVMService(a.caller, opts...)
}

func callAction(ctx context.Context, caller ActionCaller, funcName, action string, param map[string]any) (json.RawMessage, error) {
	if caller == nil {
		return nil, ikuaiapi.ErrNotConfigured
	}
	if param == nil {
		param = map[string]any{}
	}
	raw, err := caller.CallAction(ctx, funcName, action, param)
	if err != nil {
		return nil, err
	}
	if err := ikuaiapi.ParseActionEnvelope(raw); err != nil {
		return nil, err
	}
	return raw, nil
}

func isDryRunPayload(raw json.RawMessage) bool {
	var probe struct {
		DryRun bool `json:"dry_run"`
	}
	return json.Unmarshal(raw, &probe) == nil && probe.DryRun
}
