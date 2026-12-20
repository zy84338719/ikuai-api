package service

import (
	"context"
	"strings"

	ikuaiapi "github.com/zy84338719/ikuai-api"
)

// ToolsService provides typed, standardized access to iKuai 4.0 packet
// capture (tcpdump), multicast/IPTV/UDPXY (igmp_proxy, iptv, udp_proxy),
// and network diagnostics (Ping, Traceroute, speedtest, iperf) over /Action/call.
type ToolsService struct {
	caller ActionCaller
}

// NewToolsService builds a ToolsService backed by any ActionCaller.
func NewToolsService(caller ActionCaller) *ToolsService {
	return &ToolsService{caller: caller}
}

// Tools returns the typed ToolsService backed by the APIClient's web session.
func (a *APIClient) Tools() *ToolsService {
	if a == nil || a.client == nil {
		return nil
	}
	return NewToolsService(a.client.ActionClient())
}

// Tools returns the typed ToolsService sharing this ActionCaller.
func (a *ActionAPI) Tools() *ToolsService {
	if a == nil {
		return nil
	}
	return NewToolsService(a.caller)
}

func (s *ToolsService) callMap(ctx context.Context, funcName, action string, param map[string]any) (map[string]any, error) {
	raw, err := callAction(ctx, s.caller, funcName, action, param)
	if err != nil {
		return nil, err
	}
	return ikuaiapi.UnwrapActionResults(raw), nil
}

// ── Packet Capture (tcpdump — /capturePackets) ───────────────────────────────

// ListCaptures returns packet capture tasks (tcpdump.show TYPE=data,total).
func (s *ToolsService) ListCaptures(ctx context.Context) (map[string]any, error) {
	return s.callMap(ctx, "tcpdump", "show", map[string]any{"TYPE": "data,total"})
}

// ListCaptureInterfaces returns interfaces available for tcpdump capture.
func (s *ToolsService) ListCaptureInterfaces(ctx context.Context) (map[string]any, error) {
	return s.callMap(ctx, "tcpdump", "show", map[string]any{"TYPE": "interface"})
}

// GetCaptureDetail returns detail metadata for a tcpdump task.
func (s *ToolsService) GetCaptureDetail(ctx context.Context, id string) (map[string]any, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, ikuaiapi.NewError("capture id is required", ikuaiapi.WithCode(4900))
	}
	return s.callMap(ctx, "tcpdump", "show", map[string]any{"TYPE": "detail", "id": id})
}

// CaptureAction executes start/stop/del/delete on a tcpdump task ID.
func (s *ToolsService) CaptureAction(ctx context.Context, id, action string) (map[string]any, error) {
	id = strings.TrimSpace(id)
	act := strings.ToLower(strings.TrimSpace(action))
	if id == "" {
		return nil, ikuaiapi.NewError("capture id is required", ikuaiapi.WithCode(4900))
	}
	switch act {
	case "start", "stop", "del", "delete":
		return s.callMap(ctx, "tcpdump", act, map[string]any{"id": id})
	default:
		return nil, ikuaiapi.NewError("unsupported capture action: "+act, ikuaiapi.WithCode(4900))
	}
}

// ── Multicast / IPTV / UDPXY (igmp_proxy, iptv, udp_proxy) ───────────────────

// GetMulticastConfig returns combined IGMP Proxy, IPTV pass-through, and UDPXY settings.
func (s *ToolsService) GetMulticastConfig(ctx context.Context) (map[string]any, error) {
	igmp, err := s.callMap(ctx, "igmp_proxy", "show", map[string]any{"TYPE": "data,lan_interface,wan_interface"})
	if err != nil {
		return nil, err
	}
	iptv, err := s.callMap(ctx, "iptv", "show", map[string]any{"TYPE": "data,ether_info"})
	if err != nil {
		return nil, err
	}
	udpxy, err := s.callMap(ctx, "udp_proxy", "show", map[string]any{"TYPE": "total,data"})
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"igmp_proxy": igmp,
		"iptv":       iptv,
		"udp_proxy":  udpxy,
	}, nil
}

// SaveIGMPProxy saves IGMP proxy configuration (igmp_proxy.save).
func (s *ToolsService) SaveIGMPProxy(ctx context.Context, cfg map[string]any) (map[string]any, error) {
	return s.callMap(ctx, "igmp_proxy", "save", cfg)
}

// SaveIPTV saves IPTV pass-through configuration (iptv.save).
func (s *ToolsService) SaveIPTV(ctx context.Context, cfg map[string]any) (map[string]any, error) {
	return s.callMap(ctx, "iptv", "save", cfg)
}

// UDPXYAction executes up/down/del on a UDPXY forwarding entry.
func (s *ToolsService) UDPXYAction(ctx context.Context, id, action string) (map[string]any, error) {
	id = strings.TrimSpace(id)
	act := strings.ToLower(strings.TrimSpace(action))
	if id == "" {
		return nil, ikuaiapi.NewError("udpxy id is required", ikuaiapi.WithCode(4900))
	}
	switch act {
	case "up", "down", "del":
		return s.callMap(ctx, "udp_proxy", act, map[string]any{"id": id})
	default:
		return nil, ikuaiapi.NewError("unsupported udpxy action: "+act, ikuaiapi.WithCode(4900))
	}
}

// ── Network Diagnostics (Ping, Traceroute, speedtest, iperf) ─────────────────

// ListDiagnosticInterfaces returns interfaces for Ping and Traceroute tools.
func (s *ToolsService) ListDiagnosticInterfaces(ctx context.Context) (map[string]any, error) {
	pingIf, err := s.callMap(ctx, "Ping", "show", map[string]any{"TYPE": "interface"})
	if err != nil {
		return nil, err
	}
	traceIf, _ := s.callMap(ctx, "Traceroute", "show", map[string]any{"TYPE": "interface"})
	return map[string]any{
		"ping":       pingIf,
		"traceroute": traceIf,
	}, nil
}

// StartPing starts a Ping diagnostic test (Ping.start).
func (s *ToolsService) StartPing(ctx context.Context, req map[string]any) (map[string]any, error) {
	if strings.TrimSpace(ikuaiapi.ActionString(req, "host")) == "" {
		return nil, ikuaiapi.NewError("host is required", ikuaiapi.WithCode(4900))
	}
	return s.callMap(ctx, "Ping", "start", req)
}

// StopPing stops the running Ping test (Ping.stop).
func (s *ToolsService) StopPing(ctx context.Context) (map[string]any, error) {
	return s.callMap(ctx, "Ping", "stop", map[string]any{})
}

// GetPingStatus fetches Ping output (Ping.show).
func (s *ToolsService) GetPingStatus(ctx context.Context) (map[string]any, error) {
	return s.callMap(ctx, "Ping", "show", map[string]any{})
}

// StartTraceroute starts a Traceroute diagnostic test (Traceroute.start).
func (s *ToolsService) StartTraceroute(ctx context.Context, req map[string]any) (map[string]any, error) {
	if strings.TrimSpace(ikuaiapi.ActionString(req, "host")) == "" {
		return nil, ikuaiapi.NewError("host is required", ikuaiapi.WithCode(4900))
	}
	return s.callMap(ctx, "Traceroute", "start", req)
}

// StopTraceroute stops the running Traceroute test (Traceroute.stop).
func (s *ToolsService) StopTraceroute(ctx context.Context) (map[string]any, error) {
	return s.callMap(ctx, "Traceroute", "stop", map[string]any{})
}

// GetTracerouteStatus fetches Traceroute output (Traceroute.show TYPE=data).
func (s *ToolsService) GetTracerouteStatus(ctx context.Context) (map[string]any, error) {
	return s.callMap(ctx, "Traceroute", "show", map[string]any{"TYPE": "data"})
}

// GetSpeedtestInfo returns WAN interfaces, recent results, and running status for speedtest.
func (s *ToolsService) GetSpeedtestInfo(ctx context.Context) (map[string]any, error) {
	ifaces, err := s.callMap(ctx, "speedtest", "show", map[string]any{"TYPE": "interface,time"})
	if err != nil {
		return nil, err
	}
	recent, _ := s.callMap(ctx, "speedtest", "show", map[string]any{"TYPE": "recent_data"})
	return map[string]any{
		"interfaces": ifaces,
		"recent":     recent,
	}, nil
}

// StartSpeedtest triggers WAN line speed measurement (speedtest.start).
func (s *ToolsService) StartSpeedtest(ctx context.Context, interfaces []string) (map[string]any, error) {
	ifStr := "all"
	if len(interfaces) > 0 {
		ifStr = strings.Join(interfaces, ",")
	}
	return s.callMap(ctx, "speedtest", "start", map[string]any{"interface": ifStr})
}

// StopSpeedtest stops an active speed measurement (speedtest.stop).
func (s *ToolsService) StopSpeedtest(ctx context.Context) (map[string]any, error) {
	return s.callMap(ctx, "speedtest", "stop", map[string]any{})
}

// GetIperfInfo returns iperf server config, running status, and interfaces (iperf.show).
func (s *ToolsService) GetIperfInfo(ctx context.Context) (map[string]any, error) {
	return s.callMap(ctx, "iperf", "show", map[string]any{"TYPE": "service,data,interface"})
}

// SaveIperfServer saves the built-in iperf server config (iperf.save).
func (s *ToolsService) SaveIperfServer(ctx context.Context, cfg map[string]any) (map[string]any, error) {
	return s.callMap(ctx, "iperf", "save", cfg)
}

// StartIperf starts a router-side iperf throughput test (iperf.start).
func (s *ToolsService) StartIperf(ctx context.Context, cfg map[string]any) (map[string]any, error) {
	if strings.TrimSpace(ikuaiapi.ActionString(cfg, "host")) == "" {
		return nil, ikuaiapi.NewError("host is required", ikuaiapi.WithCode(4900))
	}
	return s.callMap(ctx, "iperf", "start", cfg)
}

// StopIperf stops an active iperf test (iperf.stop).
func (s *ToolsService) StopIperf(ctx context.Context) (map[string]any, error) {
	return s.callMap(ctx, "iperf", "stop", map[string]any{})
}
