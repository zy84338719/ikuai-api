package service

import (
	"context"
	"strings"

	ikuaiapi "github.com/zy84338719/ikuai-api"
)

// NetworkOpsService provides typed, standardized access to high-value iKuai 4.0
// operational /Action/call modules: ARP binding & anti-snoop (arp), multi-line
// DNS overrides (dns_replace), DHCP server pools (dhcp_server), app-protocol
// flow breakdown (monitor_app_flow), Web admin accounts (webuser), and cloud
// service binding status (register).
type NetworkOpsService struct {
	caller ActionCaller
}

// NewNetworkOpsService builds a NetworkOpsService backed by any ActionCaller.
func NewNetworkOpsService(caller ActionCaller) *NetworkOpsService {
	return &NetworkOpsService{caller: caller}
}

// NetOps returns the typed NetworkOpsService backed by the APIClient's web session.
func (a *APIClient) NetOps() *NetworkOpsService {
	if a == nil || a.client == nil {
		return nil
	}
	return NewNetworkOpsService(a.client.ActionClient())
}

// NetOps returns the typed NetworkOpsService sharing this ActionCaller.
func (a *ActionAPI) NetOps() *NetworkOpsService {
	if a == nil {
		return nil
	}
	return NewNetworkOpsService(a.caller)
}

func (s *NetworkOpsService) callMap(ctx context.Context, funcName, action string, param map[string]any) (map[string]any, error) {
	raw, err := callAction(ctx, s.caller, funcName, action, param)
	if err != nil {
		return nil, err
	}
	return ikuaiapi.UnwrapActionResults(raw), nil
}

// ── ARP Binding & Anti-Snoop (arp — /arpProtection) ──────────────────────────

// ListARP returns ARP table entries and binding states (arp.show TYPE=total,data).
func (s *NetworkOpsService) ListARP(ctx context.Context, keyword string) (map[string]any, error) {
	return s.callMap(ctx, "arp", "show", map[string]any{
		"TYPE":     "total,data",
		"limit":    "0,500",
		"ORDER_BY": "",
		"ORDER":    "",
		"keyword":  strings.TrimSpace(keyword),
	})
}

// ARPAction executes "up" (bind), "down" (unbind), or "del" on an ARP entry ID.
func (s *NetworkOpsService) ARPAction(ctx context.Context, id, action string) (map[string]any, error) {
	return netOpsIDAction(ctx, s, "arp", id, action, "up", "down", "del")
}

// ── Multi-Line DNS Overrides (dns_replace) ───────────────────────────────────

// ListMultiLineDNS returns per-WAN custom DNS rules (dns_replace.show TYPE=total,data).
func (s *NetworkOpsService) ListMultiLineDNS(ctx context.Context) (map[string]any, error) {
	return s.callMap(ctx, "dns_replace", "show", map[string]any{
		"TYPE":  "total,data",
		"limit": "0,200",
	})
}

// MultiLineDNSAction executes "up", "down", or "del" on a multi-line DNS rule.
func (s *NetworkOpsService) MultiLineDNSAction(ctx context.Context, id, action string) (map[string]any, error) {
	return netOpsIDAction(ctx, s, "dns_replace", id, action, "up", "down", "del")
}

// ── DHCP Server Pools (dhcp_server) ──────────────────────────────────────────

// ListDHCPServers returns configured DHCP server pools (dhcp_server.show TYPE=data).
func (s *NetworkOpsService) ListDHCPServers(ctx context.Context) (map[string]any, error) {
	return s.callMap(ctx, "dhcp_server", "show", map[string]any{"TYPE": "data"})
}

// DHCPServerAction executes "up", "down", or "del" on a DHCP server pool.
func (s *NetworkOpsService) DHCPServerAction(ctx context.Context, id, action string) (map[string]any, error) {
	return netOpsIDAction(ctx, s, "dhcp_server", id, action, "up", "down", "del")
}

// ── App-Protocol Flow Summary (monitor_app_flow) ─────────────────────────────

// GetAppFlowSummary returns L1/L2/L3 application protocol traffic breakdown
// (monitor_app_flow.show TYPE=proto1_flow,proto2_flow,proto3_list).
func (s *NetworkOpsService) GetAppFlowSummary(ctx context.Context) (map[string]any, error) {
	return s.callMap(ctx, "monitor_app_flow", "show", map[string]any{
		"TYPE": "proto1_flow,proto2_flow,proto3_list",
	})
}

// ── Web Admin Accounts & Cloud Service Binding (webuser / register) ──────────

// ListWebAdminUsers returns all router Web administrator accounts (webuser.show TYPE=total,data).
func (s *NetworkOpsService) ListWebAdminUsers(ctx context.Context) (map[string]any, error) {
	return s.callMap(ctx, "webuser", "show", map[string]any{
		"TYPE":  "total,data",
		"limit": "0,100",
	})
}

// DeleteWebAdminUser removes a Web administrator account (webuser.del).
func (s *NetworkOpsService) DeleteWebAdminUser(ctx context.Context, id string) (map[string]any, error) {
	return netOpsIDAction(ctx, s, "webuser", id, "del", "del")
}

// GetCloudServiceBinding returns iKuai Cloud / App Market binding status (register.show TYPE=data).
func (s *NetworkOpsService) GetCloudServiceBinding(ctx context.Context) (map[string]any, error) {
	return s.callMap(ctx, "register", "show", map[string]any{"TYPE": "data"})
}

func netOpsIDAction(ctx context.Context, s *NetworkOpsService, funcName, id, action string, allowed ...string) (map[string]any, error) {
	id = strings.TrimSpace(id)
	act := strings.ToLower(strings.TrimSpace(action))
	if id == "" {
		return nil, ikuaiapi.NewError("id is required", ikuaiapi.WithCode(4900))
	}
	for _, okAct := range allowed {
		if act == okAct {
			return s.callMap(ctx, funcName, act, map[string]any{"id": id})
		}
	}
	return nil, ikuaiapi.NewError("unsupported action: "+act, ikuaiapi.WithCode(4900))
}
