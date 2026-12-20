package service

import (
	"context"
	"fmt"
	"strings"

	ikuaiapi "github.com/zy84338719/ikuai-api"
)

// StorageService provides typed, standardized access to iKuai 4.0 file
// management (file_mgmt), RAID management (raid_mgmt), App Market (appmarket),
// and VRRP double hot standby (vrrp_config) over root /Action/call.
type StorageService struct {
	caller ActionCaller
}

// NewStorageService builds a StorageService backed by any ActionCaller.
func NewStorageService(caller ActionCaller) *StorageService {
	return &StorageService{caller: caller}
}

// Storage returns the typed StorageService backed by the APIClient's web session.
func (a *APIClient) Storage() *StorageService {
	if a == nil || a.client == nil {
		return nil
	}
	return NewStorageService(a.client.ActionClient())
}

// Storage returns the typed StorageService sharing this ActionCaller.
func (a *ActionAPI) Storage() *StorageService {
	if a == nil {
		return nil
	}
	return NewStorageService(a.caller)
}

// ── File Management (file_mgmt — /diskManagementFileManagement) ───────────────

// ListFiles lists directories and files at path (file_mgmt.show TYPE=data).
func (s *StorageService) ListFiles(ctx context.Context, path string) (map[string]any, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		path = "/"
	}
	raw, err := callAction(ctx, s.caller, "file_mgmt", "show", map[string]any{
		"TYPE": "data",
		"path": path,
	})
	if err != nil {
		return nil, err
	}
	return ikuaiapi.UnwrapActionResults(raw), nil
}

// CreateDir creates a subdirectory under path (file_mgmt.newdir).
func (s *StorageService) CreateDir(ctx context.Context, path, name string) (map[string]any, error) {
	path = strings.TrimSpace(path)
	name = strings.TrimSpace(name)
	if path == "" || name == "" {
		return nil, ikuaiapi.NewError("path and name are required", ikuaiapi.WithCode(4900))
	}
	raw, err := callAction(ctx, s.caller, "file_mgmt", "newdir", map[string]any{
		"path": path,
		"name": name,
	})
	if err != nil {
		return nil, err
	}
	return ikuaiapi.UnwrapActionResults(raw), nil
}

// RemoveFile deletes a file or directory at path/name (file_mgmt.remove).
func (s *StorageService) RemoveFile(ctx context.Context, path, name string) (map[string]any, error) {
	path = strings.TrimSpace(path)
	name = strings.TrimSpace(name)
	if path == "" || name == "" {
		return nil, ikuaiapi.NewError("path and name are required", ikuaiapi.WithCode(4900))
	}
	raw, err := callAction(ctx, s.caller, "file_mgmt", "remove", map[string]any{
		"path": path,
		"name": name,
	})
	if err != nil {
		return nil, err
	}
	return ikuaiapi.UnwrapActionResults(raw), nil
}

// RenameFile renames oldName to newName inside path (file_mgmt.rename).
func (s *StorageService) RenameFile(ctx context.Context, path, oldName, newName string) (map[string]any, error) {
	path = strings.TrimSpace(path)
	oldName = strings.TrimSpace(oldName)
	newName = strings.TrimSpace(newName)
	if path == "" || oldName == "" || newName == "" {
		return nil, ikuaiapi.NewError("path, old_name, and new_name are required", ikuaiapi.WithCode(4900))
	}
	raw, err := callAction(ctx, s.caller, "file_mgmt", "rename", map[string]any{
		"path":     path,
		"old_name": oldName,
		"new_name": newName,
	})
	if err != nil {
		return nil, err
	}
	return ikuaiapi.UnwrapActionResults(raw), nil
}

// ── RAID Management (raid_mgmt — /diskManagementRaidManagement) ───────────────

// ListRAID returns software RAID arrays (raid_mgmt.show TYPE=data).
func (s *StorageService) ListRAID(ctx context.Context, keyword string) (map[string]any, error) {
	raw, err := callAction(ctx, s.caller, "raid_mgmt", "show", map[string]any{
		"TYPE":     "data",
		"limit":    "0,500",
		"ORDER_BY": "",
		"ORDER":    "",
		"keyword":  strings.TrimSpace(keyword),
	})
	if err != nil {
		return nil, err
	}
	return ikuaiapi.UnwrapActionResults(raw), nil
}

// UpdateRAID updates a RAID array comment (raid_mgmt.edit).
func (s *StorageService) UpdateRAID(ctx context.Context, id, comment string) (map[string]any, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, ikuaiapi.NewError("raid id is required", ikuaiapi.WithCode(4900))
	}
	raw, err := callAction(ctx, s.caller, "raid_mgmt", "edit", map[string]any{
		"id":      id,
		"comment": EncodeDockerString(strings.TrimSpace(comment)),
	})
	if err != nil {
		return nil, err
	}
	return ikuaiapi.UnwrapActionResults(raw), nil
}

// DeleteRAID deletes a software RAID array (raid_mgmt.del).
func (s *StorageService) DeleteRAID(ctx context.Context, id string) (map[string]any, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, ikuaiapi.NewError("raid id is required", ikuaiapi.WithCode(4900))
	}
	raw, err := callAction(ctx, s.caller, "raid_mgmt", "del", map[string]any{"id": id})
	if err != nil {
		return nil, err
	}
	return ikuaiapi.UnwrapActionResults(raw), nil
}

// ── App Market (appmarket — /applicationMarket) ───────────────────────────────

// AppMarketStatus returns containerd readiness and Docker workdisk status (appmarket.show).
func (s *StorageService) AppMarketStatus(ctx context.Context) (map[string]any, error) {
	raw, err := callAction(ctx, s.caller, "appmarket", "show", map[string]any{"TYPE": "containterd_status"})
	if err != nil {
		return nil, err
	}
	return ikuaiapi.UnwrapActionResults(raw), nil
}

// ListAppMarket returns installed and catalog App Market apps (appmarket.show TYPE=apps_data,data).
func (s *StorageService) ListAppMarket(ctx context.Context) (map[string]any, error) {
	raw, err := callAction(ctx, s.caller, "appmarket", "show", map[string]any{
		"TYPE":  "apps_data,data",
		"limit": "0,100",
	})
	if err != nil {
		return nil, err
	}
	return ikuaiapi.UnwrapActionResults(raw), nil
}

// AppMarketAction executes up/down/install/uninstall/sync_apps for an app ID.
func (s *StorageService) AppMarketAction(ctx context.Context, appID, action string) (map[string]any, error) {
	act := strings.ToLower(strings.TrimSpace(action))
	switch act {
	case "sync_apps":
		raw, err := callAction(ctx, s.caller, "appmarket", "show", map[string]any{"TYPE": "sync_apps"})
		if err != nil {
			return nil, err
		}
		return ikuaiapi.UnwrapActionResults(raw), nil
	case "up", "down", "install", "uninstall":
		appID = strings.TrimSpace(appID)
		if appID == "" {
			return nil, ikuaiapi.NewError("appid is required", ikuaiapi.WithCode(4900))
		}
		raw, err := callAction(ctx, s.caller, "appmarket", act, map[string]any{"appid": appID})
		if err != nil {
			return nil, err
		}
		return ikuaiapi.UnwrapActionResults(raw), nil
	default:
		return nil, ikuaiapi.NewError("unsupported appmarket action: "+act, ikuaiapi.WithCode(4900))
	}
}

// ── Double Hot Standby / VRRP (vrrp_config — /doubleHotStandby) ──────────────

// GetVRRP returns full double hot standby / VRRP configuration, sync status, and available interfaces.
func (s *StorageService) GetVRRP(ctx context.Context) (map[string]any, error) {
	raw, err := callAction(ctx, s.caller, "vrrp_config", "show", map[string]any{
		"TYPE": "data,ht_data,remote_data,remote_ht_data,status,interface,wan_interface",
	})
	if err != nil {
		return nil, err
	}
	return ikuaiapi.UnwrapActionResults(raw), nil
}

// SaveVRRP persists VRRP configuration (vrrp_config.save).
func (s *StorageService) SaveVRRP(ctx context.Context, cfg map[string]any) (map[string]any, error) {
	if len(cfg) == 0 {
		return nil, ikuaiapi.NewError("vrrp config payload is required", ikuaiapi.WithCode(4900))
	}
	raw, err := callAction(ctx, s.caller, "vrrp_config", "save", cfg)
	if err != nil {
		return nil, err
	}
	return ikuaiapi.UnwrapActionResults(raw), nil
}

// VRRPWebSync triggers manual config sync across the VRRP pair (vrrp_config.websync).
func (s *StorageService) VRRPWebSync(ctx context.Context, modules string) (map[string]any, error) {
	raw, err := callAction(ctx, s.caller, "vrrp_config", "websync", map[string]any{
		"modules": strings.TrimSpace(modules),
	})
	if err != nil {
		return nil, err
	}
	return ikuaiapi.UnwrapActionResults(raw), nil
}

// VRRPPower starts (true -> vrrp_start) or stops (false -> vrrp_stop) VRRP hot standby.
func (s *StorageService) VRRPPower(ctx context.Context, start bool) (map[string]any, error) {
	act := "vrrp_stop"
	if start {
		act = "vrrp_start"
	}
	raw, err := callAction(ctx, s.caller, "vrrp_config", act, map[string]any{})
	if err != nil {
		return nil, err
	}
	return ikuaiapi.UnwrapActionResults(raw), nil
}

// FileDownloadPath builds the browser download URL for a file managed by file_mgmt.
func FileDownloadPath(baseURL, path, filename string) string {
	return fmt.Sprintf("%s/Action/disk/download?path=%s&filename=%s",
		strings.TrimRight(strings.TrimSpace(baseURL), "/"),
		encodePathSlash(path),
		encodePathSlash(filename),
	)
}

func encodePathSlash(raw string) string {
	s := EncodeDockerString(raw)
	return strings.ReplaceAll(s, "%2F", "/")
}
