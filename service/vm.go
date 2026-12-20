package service

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	ikuaiapi "github.com/zy84338719/ikuai-api"
)

// VMServiceOption configures a VMService instance.
type VMServiceOption func(*VMService)

// WithVMRestartDelay overrides the settle delay between qemu down and up on
// Power(..., "restart").
func WithVMRestartDelay(d time.Duration) VMServiceOption {
	return func(s *VMService) {
		if d >= 0 {
			s.restartDelay = d
		}
	}
}

// VMService provides typed, standardized access to iKuai 4.0's native QEMU/KVM
// Virtual Machine module (func_name="qemu") over root /Action/call.
type VMService struct {
	caller       ActionCaller
	restartDelay time.Duration
}

// NewVMService builds a VMService backed by any ActionCaller.
func NewVMService(caller ActionCaller, opts ...VMServiceOption) *VMService {
	s := &VMService{
		caller:       caller,
		restartDelay: 800 * time.Millisecond,
	}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

// VM returns the typed QEMU/KVM Virtual Machine service backed by the
// APIClient's web session (configured via ikuaiapi.WithWebCredentials).
func (a *APIClient) VM(opts ...VMServiceOption) *VMService {
	if a == nil || a.client == nil {
		return nil
	}
	return NewVMService(a.client.ActionClient(), opts...)
}

// VirtualMachine represents one QEMU/KVM virtual machine entry.
type VirtualMachine struct {
	ID       int            `json:"id"`
	Name     string         `json:"name"`
	Status   int            `json:"status"` // 1=running, 0=stopped
	VNCPort  int            `json:"vnc_port"`
	VNCACL   int            `json:"vnc_acl"`
	CPUCores int            `json:"cpu_cores"`
	MemSize  int            `json:"mem_size"`
	Raw      map[string]any `json:"raw,omitempty"`
}

// VMListResult holds the normalized list of QEMU/KVM virtual machines along
// with the raw unwrapped results map from qemu.show.
type VMListResult struct {
	Total int              `json:"total"`
	Items []VirtualMachine `json:"items"`
	Raw   map[string]any   `json:"raw"`
}

// VMConsoleInfo describes the noVNC browser console endpoint for a VM.
type VMConsoleInfo struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Status  int    `json:"status"`
	VNCPort int    `json:"vnc_port"`
	VNCACL  int    `json:"vnc_acl"`
	VNCPath string `json:"vnc_path"`
	VNCURL  string `json:"vnc_url"`
}

// List returns all configured QEMU/KVM virtual machines (qemu.show TYPE=total,data).
func (s *VMService) List(ctx context.Context) (*VMListResult, error) {
	raw, err := callAction(ctx, s.caller, "qemu", "show", map[string]any{"TYPE": "total,data"})
	if err != nil {
		return nil, err
	}
	res := ikuaiapi.UnwrapActionResults(raw)
	list := ikuaiapi.ExtractActionList(raw, "data")
	items := make([]VirtualMachine, 0, len(list))
	for _, row := range list {
		items = append(items, VirtualMachine{
			ID:       ikuaiapi.ActionInt(row, "id"),
			Name:     ikuaiapi.ActionString(row, "name", "tagname"),
			Status:   ikuaiapi.ActionInt(row, "status"),
			VNCPort:  ikuaiapi.ActionInt(row, "vnc_port"),
			VNCACL:   ikuaiapi.ActionInt(row, "vnc_acl"),
			CPUCores: ikuaiapi.ActionInt(row, "cpu_cores"),
			MemSize:  ikuaiapi.ActionInt(row, "mem_size"),
			Raw:      row,
		})
	}
	total := ikuaiapi.ActionInt(res, "total")
	if total == 0 && len(items) > 0 {
		total = len(items)
	}
	return &VMListResult{
		Total: total,
		Items: items,
		Raw:   res,
	}, nil
}

// Resources returns available storage partitions, network bridges, USB devices,
// and VFIO passthrough NIC groups (qemu.show TYPE=partlist,interface,usb_info,vfio_ethlist).
func (s *VMService) Resources(ctx context.Context, path string) (map[string]any, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		path = "/"
	}
	raw, err := callAction(ctx, s.caller, "qemu", "show", map[string]any{
		"TYPE": "partlist,interface,usb_info,vfio_ethlist",
		"path": path,
	})
	if err != nil {
		return nil, err
	}
	return ikuaiapi.UnwrapActionResults(raw), nil
}

// CheckEnv probes KVM hardware virtualization support on the router (qemu.check_env).
func (s *VMService) CheckEnv(ctx context.Context) (map[string]any, error) {
	raw, err := callAction(ctx, s.caller, "qemu", "check_env", map[string]any{})
	if err != nil {
		return nil, err
	}
	return ikuaiapi.UnwrapActionResults(raw), nil
}

// Create registers a new QEMU/KVM virtual machine (qemu.add).
func (s *VMService) Create(ctx context.Context, spec map[string]any) (map[string]any, error) {
	name := strings.TrimSpace(ikuaiapi.ActionString(spec, "name", "tagname"))
	if name == "" {
		return nil, ikuaiapi.NewError("name is required", ikuaiapi.WithCode(4900))
	}
	raw, err := callAction(ctx, s.caller, "qemu", "add", spec)
	if err != nil {
		return nil, err
	}
	return ikuaiapi.UnwrapActionResults(raw), nil
}

// Update edits an existing QEMU/KVM virtual machine configuration (qemu.edit).
func (s *VMService) Update(ctx context.Context, id string, spec map[string]any) (map[string]any, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, ikuaiapi.NewError("vm id is required", ikuaiapi.WithCode(4900))
	}
	req := cloneMap(spec)
	req["id"] = id
	raw, err := callAction(ctx, s.caller, "qemu", "edit", req)
	if err != nil {
		return nil, err
	}
	return ikuaiapi.UnwrapActionResults(raw), nil
}

// Delete removes a virtual machine (qemu.del).
func (s *VMService) Delete(ctx context.Context, id string) (map[string]any, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, ikuaiapi.NewError("vm id is required", ikuaiapi.WithCode(4900))
	}
	raw, err := callAction(ctx, s.caller, "qemu", "del", map[string]any{"id": id})
	if err != nil {
		return nil, err
	}
	return ikuaiapi.UnwrapActionResults(raw), nil
}

// Start boots a virtual machine (qemu.up).
func (s *VMService) Start(ctx context.Context, id string) (map[string]any, error) {
	return s.Power(ctx, id, "up")
}

// Stop gracefully shuts down a virtual machine (qemu.down).
func (s *VMService) Stop(ctx context.Context, id string) (map[string]any, error) {
	return s.Power(ctx, id, "down")
}

// ForceStop forcibly powers off a virtual machine (qemu.down with force=1).
func (s *VMService) ForceStop(ctx context.Context, id string) (map[string]any, error) {
	return s.Power(ctx, id, "force-down")
}

// Restart gracefully stops and then boots a virtual machine.
func (s *VMService) Restart(ctx context.Context, id string) (map[string]any, error) {
	return s.Power(ctx, id, "restart")
}

// Power executes a VM power action: "up" | "down" | "stop" | "force-down" |
// "force_stop" | "restart".
func (s *VMService) Power(ctx context.Context, id, action string) (map[string]any, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, ikuaiapi.NewError("vm id is required", ikuaiapi.WithCode(4900))
	}
	act := strings.ToLower(strings.TrimSpace(action))
	switch act {
	case "up":
		raw, err := callAction(ctx, s.caller, "qemu", "up", map[string]any{"id": id})
		if err != nil {
			return nil, err
		}
		return ikuaiapi.UnwrapActionResults(raw), nil
	case "down", "stop":
		raw, err := callAction(ctx, s.caller, "qemu", "down", map[string]any{"id": id})
		if err != nil {
			return nil, err
		}
		return ikuaiapi.UnwrapActionResults(raw), nil
	case "force-down", "force_stop":
		raw, err := callAction(ctx, s.caller, "qemu", "down", map[string]any{"id": id, "force": 1})
		if err != nil {
			return nil, err
		}
		return ikuaiapi.UnwrapActionResults(raw), nil
	case "restart":
		downRaw, err := callAction(ctx, s.caller, "qemu", "down", map[string]any{"id": id})
		if err != nil {
			return nil, err
		}
		if isDryRunPayload(downRaw) {
			return ikuaiapi.UnwrapActionResults(downRaw), nil
		}
		if s.restartDelay > 0 {
			time.Sleep(s.restartDelay)
		}
		raw, err := callAction(ctx, s.caller, "qemu", "up", map[string]any{"id": id})
		if err != nil {
			return nil, err
		}
		return ikuaiapi.UnwrapActionResults(raw), nil
	default:
		return nil, ikuaiapi.NewError("unsupported vm action: "+act, ikuaiapi.WithCode(4900))
	}
}

// ListSnapshots returns snapshots for a virtual machine (qemu.show TYPE=snapshot).
func (s *VMService) ListSnapshots(ctx context.Context, id string) (map[string]any, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, ikuaiapi.NewError("vm id is required", ikuaiapi.WithCode(4900))
	}
	raw, err := callAction(ctx, s.caller, "qemu", "show", map[string]any{
		"id":       id,
		"TYPE":     "snapshot",
		"ORDER_BY": "",
		"ORDER":    "",
	})
	if err != nil {
		return nil, err
	}
	return ikuaiapi.UnwrapActionResults(raw), nil
}

// CreateSnapshot creates a named snapshot for a VM.
func (s *VMService) CreateSnapshot(ctx context.Context, id, snapshotName string) (map[string]any, error) {
	return s.SnapshotAction(ctx, id, "create", snapshotName)
}

// ApplySnapshot rolls a VM back to a named snapshot.
func (s *VMService) ApplySnapshot(ctx context.Context, id, snapshotName string) (map[string]any, error) {
	return s.SnapshotAction(ctx, id, "apply", snapshotName)
}

// DeleteSnapshot deletes a named snapshot from a VM.
func (s *VMService) DeleteSnapshot(ctx context.Context, id, snapshotName string) (map[string]any, error) {
	return s.SnapshotAction(ctx, id, "delete", snapshotName)
}

// SnapshotAction executes "create", "apply", or "delete" on a VM snapshot (qemu.snapshot).
func (s *VMService) SnapshotAction(ctx context.Context, id, action, snapshotName string) (map[string]any, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, ikuaiapi.NewError("vm id is required", ikuaiapi.WithCode(4900))
	}
	act := strings.ToLower(strings.TrimSpace(action))
	name := strings.TrimSpace(snapshotName)
	if name == "" {
		return nil, ikuaiapi.NewError("snapshot_name is required", ikuaiapi.WithCode(4900))
	}
	switch act {
	case "create", "apply", "delete":
		raw, err := callAction(ctx, s.caller, "qemu", "snapshot", map[string]any{
			"id":            id,
			"action":        act,
			"snapshot_name": name,
		})
		if err != nil {
			return nil, err
		}
		return ikuaiapi.UnwrapActionResults(raw), nil
	default:
		return nil, ikuaiapi.NewError("unsupported snapshot action: "+act, ikuaiapi.WithCode(4900))
	}
}

// Logs returns runtime logs for a VM (qemu.show TYPE=log).
func (s *VMService) Logs(ctx context.Context, id string) (map[string]any, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, ikuaiapi.NewError("vm id is required", ikuaiapi.WithCode(4900))
	}
	raw, err := callAction(ctx, s.caller, "qemu", "show", map[string]any{
		"id":   id,
		"TYPE": "log",
	})
	if err != nil {
		return nil, err
	}
	return ikuaiapi.UnwrapActionResults(raw), nil
}

// ConsoleInfo returns noVNC browser console details for the given VM ID.
// VNCPath is always populated; VNCURL is populated when baseHost is non-empty
// and the VM has a positive VNC port.
func (s *VMService) ConsoleInfo(ctx context.Context, id, baseHost string) (*VMConsoleInfo, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, ikuaiapi.NewError("vm id is required", ikuaiapi.WithCode(4900))
	}
	raw, err := callAction(ctx, s.caller, "qemu", "show", map[string]any{"TYPE": "total,data"})
	if err != nil {
		return nil, err
	}
	for _, r := range ikuaiapi.ExtractActionList(raw, "data") {
		rowID := ikuaiapi.ActionString(r, "id")
		if rowID == "" {
			if n := ikuaiapi.ActionInt(r, "id"); n > 0 {
				rowID = strconv.Itoa(n)
			}
		}
		if rowID == id {
			port := ikuaiapi.ActionInt(r, "vnc_port")
			host := strings.TrimSpace(baseHost)
			vncPath := fmt.Sprintf("/vnc/index.html?%d", port)
			vncURL := vncPath
			if host != "" && port > 0 {
				vncURL = fmt.Sprintf("https://%s%s", host, vncPath)
			}
			return &VMConsoleInfo{
				ID:      id,
				Name:    ikuaiapi.ActionString(r, "name"),
				Status:  ikuaiapi.ActionInt(r, "status"),
				VNCPort: port,
				VNCACL:  ikuaiapi.ActionInt(r, "vnc_acl"),
				VNCPath: vncPath,
				VNCURL:  vncURL,
			}, nil
		}
	}
	return nil, ikuaiapi.NewError("virtual machine not found", ikuaiapi.WithHTTPStatus(404), ikuaiapi.WithCause(ErrNotFound))
}
