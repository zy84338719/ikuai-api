package service

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	ikuaiapi "github.com/zy84338719/ikuai-api"
)

// AdminService provides typed, standardized access to remaining iKuai 4.0
// administrative /Action/call modules: API Tokens (api_tokens), custom
// protocols (dprotos / dprotos_l7), notification push (notice_*), DDNS,
// reboot plans, WOL, auto-backup, SSL certificates, cloud firewall, and watchdog.
type AdminService struct {
	caller ActionCaller
}

// NewAdminService builds an AdminService backed by any ActionCaller.
func NewAdminService(caller ActionCaller) *AdminService {
	return &AdminService{caller: caller}
}

// Admin returns the typed AdminService backed by the APIClient's web session.
func (a *APIClient) Admin() *AdminService {
	if a == nil || a.client == nil {
		return nil
	}
	return NewAdminService(a.client.ActionClient())
}

// Admin returns the typed AdminService sharing this ActionCaller.
func (a *ActionAPI) Admin() *AdminService {
	if a == nil {
		return nil
	}
	return NewAdminService(a.caller)
}

// APITokenCreateRequest configures api_tokens.add (/apiTokenAdd).
type APITokenCreateRequest struct {
	TagName     string `json:"tagname"`
	Permissions string `json:"permissions"` // "r" (read-only) | "rw" (read-write)
	ExpiresAt   int    `json:"expires_at"`  // 0 = never expires, or 1..365 days
	Comment     string `json:"comment,omitempty"`
}

// APITokenStatus summarizes router-level API token constraints (url, expiry cap, group, count).
type APITokenStatus struct {
	URL       string         `json:"url"`
	ExpiresAt int            `json:"expires_at"` // -1 = no cap, else unix timestamp
	GroupID   int            `json:"group_id"`
	UserTotal int            `json:"user_total"`
	Raw       map[string]any `json:"raw,omitempty"`
}

func (s *AdminService) invoke(ctx context.Context, funcName, action string, param map[string]any) (map[string]any, error) {
	raw, err := callAction(ctx, s.caller, funcName, action, param)
	if err != nil {
		return nil, err
	}
	return ikuaiapi.UnwrapActionResults(raw), nil
}

func (s *AdminService) invokeList(ctx context.Context, funcName string, param map[string]any) (map[string]any, error) {
	return s.invoke(ctx, funcName, "show", param)
}

// ── API Tokens (api_tokens — /loginManagementApiToken & /apiTokenAdd) ───────

// ListAPITokens returns all configured router API tokens (api_tokens.show TYPE=total,data).
func (s *AdminService) ListAPITokens(ctx context.Context) (map[string]any, error) {
	return s.invokeList(ctx, "api_tokens", map[string]any{"TYPE": "total,data"})
}

// GetAPITokenStatus returns API token router metadata (url, expires_at, group_id, user_total).
func (s *AdminService) GetAPITokenStatus(ctx context.Context) (*APITokenStatus, error) {
	st := &APITokenStatus{Raw: map[string]any{}}
	if res, err := s.invokeList(ctx, "api_tokens", map[string]any{"TYPE": "url"}); err == nil {
		st.URL = ikuaiapi.ActionString(res, "url")
		st.Raw["url"] = res
	}
	if res, err := s.invokeList(ctx, "api_tokens", map[string]any{"TYPE": "expires_at"}); err == nil {
		st.ExpiresAt = ikuaiapi.ActionInt(res, "expires_at")
		st.Raw["expires_at"] = res
	}
	if res, err := s.invokeList(ctx, "api_tokens", map[string]any{"TYPE": "user_group"}); err == nil {
		st.GroupID = ikuaiapi.ActionInt(res, "group_id")
		st.Raw["user_group"] = res
	}
	if res, err := s.invokeList(ctx, "api_tokens", map[string]any{"TYPE": "user_total"}); err == nil {
		st.UserTotal = ikuaiapi.ActionInt(res, "user_total")
		st.Raw["user_total"] = res
	}
	return st, nil
}

// CreateAPIToken creates a new router API token via api_tokens.add (/apiTokenAdd).
func (s *AdminService) CreateAPIToken(ctx context.Context, req APITokenCreateRequest) (map[string]any, error) {
	tag := strings.TrimSpace(req.TagName)
	if tag == "" {
		return nil, ikuaiapi.NewError("tagname is required", ikuaiapi.WithCode(4900))
	}
	perm := strings.ToLower(strings.TrimSpace(req.Permissions))
	if perm == "" {
		perm = "r"
	}
	if perm != "r" && perm != "rw" {
		return nil, ikuaiapi.NewError("permissions must be 'r' or 'rw'", ikuaiapi.WithCode(4900))
	}
	if req.ExpiresAt < 0 || req.ExpiresAt > 365 {
		return nil, ikuaiapi.NewError("expires_at must be 0 (never) or between 1 and 365 days", ikuaiapi.WithCode(4900))
	}
	return s.invoke(ctx, "api_tokens", "add", map[string]any{
		"tagname":     tag,
		"permissions": perm,
		"expires_at":  req.ExpiresAt,
		"comment":     strings.TrimSpace(req.Comment),
	})
}

// DeleteAPIToken removes one or more API tokens by ID via api_tokens.del.
func (s *AdminService) DeleteAPIToken(ctx context.Context, ids []int) (map[string]any, error) {
	cleaned := make([]string, 0, len(ids))
	for _, id := range ids {
		if id > 0 {
			cleaned = append(cleaned, strconv.Itoa(id))
		}
	}
	if len(cleaned) == 0 {
		return nil, ikuaiapi.NewError("at least one valid token id is required", ikuaiapi.WithCode(4900))
	}
	return s.invoke(ctx, "api_tokens", "del", map[string]any{"id": strings.Join(cleaned, ",")})
}

// ── Custom & Advanced Custom Protocols (dprotos / dprotos_l7) ────────────────

// ListCustomProtocols lists custom transport protocols (dprotos.show).
func (s *AdminService) ListCustomProtocols(ctx context.Context, page, limit int) (map[string]any, error) {
	if page <= 0 {
		page = 1
	}
	if limit <= 0 {
		limit = 50
	}
	return s.invokeList(ctx, "dprotos", map[string]any{
		"TYPE":  "total,data",
		"limit": fmt.Sprintf("%d,%d", (page-1)*limit, limit),
	})
}

// CustomProtocolAction executes up/down/del on a custom protocol rule.
func (s *AdminService) CustomProtocolAction(ctx context.Context, id, action string) (map[string]any, error) {
	id = strings.TrimSpace(id)
	act := strings.ToLower(strings.TrimSpace(action))
	if id == "" {
		return nil, ikuaiapi.NewError("id is required", ikuaiapi.WithCode(4900))
	}
	switch act {
	case "up", "down", "del":
		return s.invoke(ctx, "dprotos", act, map[string]any{"id": id})
	default:
		return nil, ikuaiapi.NewError("unsupported custom protocol action: "+act, ikuaiapi.WithCode(4900))
	}
}

// ListAdvancedCustomProtocols lists L7 advanced custom protocols (dprotos_l7.show).
func (s *AdminService) ListAdvancedCustomProtocols(ctx context.Context, page, limit int) (map[string]any, error) {
	if page <= 0 {
		page = 1
	}
	if limit <= 0 {
		limit = 50
	}
	return s.invokeList(ctx, "dprotos_l7", map[string]any{
		"TYPE":  "total,data",
		"limit": fmt.Sprintf("%d,%d", (page-1)*limit, limit),
	})
}

// AdvancedCustomProtocolAction executes up/down/del on an L7 custom protocol rule.
func (s *AdminService) AdvancedCustomProtocolAction(ctx context.Context, id, action string) (map[string]any, error) {
	id = strings.TrimSpace(id)
	act := strings.ToLower(strings.TrimSpace(action))
	if id == "" {
		return nil, ikuaiapi.NewError("id is required", ikuaiapi.WithCode(4900))
	}
	switch act {
	case "up", "down", "del":
		return s.invoke(ctx, "dprotos_l7", act, map[string]any{"id": id})
	default:
		return nil, ikuaiapi.NewError("unsupported advanced custom protocol action: "+act, ikuaiapi.WithCode(4900))
	}
}

// ── Notification Push (notice_temp / notice_cycle / notice_remind / notice_expires)

// ListNoticeTemplates returns notification message templates (notice_temp.show TYPE=data).
func (s *AdminService) ListNoticeTemplates(ctx context.Context) (map[string]any, error) {
	return s.invokeList(ctx, "notice_temp", map[string]any{"TYPE": "data"})
}

// ListNoticeRules lists notification push rules for kind: cycle | remind | expires.
func (s *AdminService) ListNoticeRules(ctx context.Context, kind string) (map[string]any, error) {
	fn, err := noticeFuncName(kind)
	if err != nil {
		return nil, err
	}
	return s.invokeList(ctx, fn, map[string]any{"TYPE": "total,data", "limit": "0,200"})
}

// NoticeRuleAction executes up/down/del on a notification push rule.
func (s *AdminService) NoticeRuleAction(ctx context.Context, kind, id, action string) (map[string]any, error) {
	fn, err := noticeFuncName(kind)
	if err != nil {
		return nil, err
	}
	id = strings.TrimSpace(id)
	act := strings.ToLower(strings.TrimSpace(action))
	if id == "" {
		return nil, ikuaiapi.NewError("id is required", ikuaiapi.WithCode(4900))
	}
	switch act {
	case "up", "down", "del":
		return s.invoke(ctx, fn, act, map[string]any{"id": id})
	default:
		return nil, ikuaiapi.NewError("unsupported notice rule action: "+act, ikuaiapi.WithCode(4900))
	}
}

func noticeFuncName(kind string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "cycle", "notice_cycle":
		return "notice_cycle", nil
	case "remind", "notice_remind":
		return "notice_remind", nil
	case "expires", "notice_expires":
		return "notice_expires", nil
	default:
		return "", ikuaiapi.NewError("unsupported notice kind: "+kind, ikuaiapi.WithCode(4900))
	}
}

// ── DDNS, Reboot Plans, WOL, Auto Backup, SSL, Cloud Firewall, Watchdog ──────

// ListDDNS returns dynamic DNS entries (ddns.show TYPE=total,data).
func (s *AdminService) ListDDNS(ctx context.Context) (map[string]any, error) {
	return s.invokeList(ctx, "ddns", map[string]any{"TYPE": "total,data", "limit": "0,200"})
}

// DDNSAction executes up/down/del on a DDNS rule.
func (s *AdminService) DDNSAction(ctx context.Context, id, action string) (map[string]any, error) {
	return s.simpleIDAction(ctx, "ddns", id, action, "up", "down", "del")
}

// ListRebootPlans returns scheduled reboot/shutdown plans (reboots.show TYPE=total,data).
func (s *AdminService) ListRebootPlans(ctx context.Context) (map[string]any, error) {
	return s.invokeList(ctx, "reboots", map[string]any{"TYPE": "total,data", "limit": "0,200"})
}

// RebootPlanAction executes up/down/del on a reboot plan.
func (s *AdminService) RebootPlanAction(ctx context.Context, id, action string) (map[string]any, error) {
	return s.simpleIDAction(ctx, "reboots", id, action, "up", "down", "del")
}

// ListWOL returns Wake-on-LAN devices (wakeup.show TYPE=total,data).
func (s *AdminService) ListWOL(ctx context.Context) (map[string]any, error) {
	return s.invokeList(ctx, "wakeup", map[string]any{"TYPE": "total,data", "limit": "0,200"})
}

// WOLAction executes up/down/del/wake_id on a WOL device.
func (s *AdminService) WOLAction(ctx context.Context, id, action string) (map[string]any, error) {
	return s.simpleIDAction(ctx, "wakeup", id, action, "up", "down", "del", "wake_id")
}

// GetAutoBackup returns scheduled auto-backup configuration (backup.show TYPE=data).
func (s *AdminService) GetAutoBackup(ctx context.Context) (map[string]any, error) {
	return s.invokeList(ctx, "backup", map[string]any{"TYPE": "data"})
}

// GetSSLCertificate returns the router's custom SSL certificate configuration (key_manager.show).
func (s *AdminService) GetSSLCertificate(ctx context.Context) (map[string]any, error) {
	return s.invokeList(ctx, "key_manager", map[string]any{})
}

// GetCloudFirewallStatus returns cloud firewall install and license status.
func (s *AdminService) GetCloudFirewallStatus(ctx context.Context) (map[string]any, error) {
	out := map[string]any{}
	if st, err := s.invokeList(ctx, "firewall", map[string]any{"TYPE": "status"}); err == nil {
		out["status"] = st
	}
	if lic, err := s.invokeList(ctx, "ik_firewall", map[string]any{"TYPE": "license"}); err == nil {
		out["license"] = lic
	}
	return out, nil
}

// GetWatchdog returns hardware watchdog settings (watchdog.show).
func (s *AdminService) GetWatchdog(ctx context.Context) (map[string]any, error) {
	return s.invokeList(ctx, "watchdog", map[string]any{})
}

func (s *AdminService) simpleIDAction(ctx context.Context, funcName, id, action string, allowed ...string) (map[string]any, error) {
	id = strings.TrimSpace(id)
	act := strings.ToLower(strings.TrimSpace(action))
	if id == "" {
		return nil, ikuaiapi.NewError("id is required", ikuaiapi.WithCode(4900))
	}
	for _, okAct := range allowed {
		if act == okAct {
			return s.invoke(ctx, funcName, act, map[string]any{"id": id})
		}
	}
	return nil, ikuaiapi.NewError("unsupported action: "+act, ikuaiapi.WithCode(4900))
}
