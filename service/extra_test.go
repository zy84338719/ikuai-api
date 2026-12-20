package service

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	ikuaiapi "github.com/zy84338719/ikuai-api"
)

func TestAdminStorageToolsServicesEndToEnd(t *testing.T) {
	calls := make([]string, 0, 32)
	mockRouter := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		var req struct {
			FuncName string         `json:"func_name"`
			Action   string         `json:"action"`
			Param    map[string]any `json:"param"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		calls = append(calls, req.FuncName+"."+req.Action)
		switch req.FuncName {
		case "api_tokens":
			if req.Action == "show" && req.Param["TYPE"] == "total,data" {
				_, _ = w.Write([]byte(`{"code":0,"results":{"total":2,"data":[{"id":1,"tagname":"ai","username":"zhangyi","enabled":"yes","expires_at":0,"created_at":1791169092}]}}`))
				return
			}
			if req.Action == "show" && req.Param["TYPE"] == "url" {
				_, _ = w.Write([]byte(`{"code":0,"results":{"url":""}}`))
				return
			}
			if req.Action == "show" && req.Param["TYPE"] == "user_total" {
				_, _ = w.Write([]byte(`{"code":0,"results":{"user_total":2}}`))
				return
			}
			_, _ = w.Write([]byte(`{"code":0,"results":{"taskid":"t-1"}}`))
		case "file_mgmt":
			if req.Action == "show" {
				_, _ = w.Write([]byte(`{"code":0,"results":{"data":[{"f_name":"disk","st_type":0,"st_size":460535721984}]}}`))
				return
			}
			_, _ = w.Write([]byte(`{"code":0,"results":{"ok":true}}`))
		case "raid_mgmt", "appmarket", "vrrp_config", "tcpdump", "igmp_proxy", "iptv", "udp_proxy",
			"Ping", "Traceroute", "speedtest", "iperf", "notice_temp", "notice_cycle", "dprotos", "ddns", "reboots", "wakeup", "backup", "key_manager", "firewall", "watchdog":
			_, _ = w.Write([]byte(`{"code":0,"results":{"data":[],"ok":true}}`))
		default:
			_, _ = w.Write([]byte(`{"code":3001,"message":"unknown"}`))
		}
	}))
	defer mockRouter.Close()

	ac, err := ikuaiapi.NewActionClient(mockRouter.URL, ikuaiapi.WithActionTokenFallback("tok"))
	if err != nil {
		t.Fatalf("NewActionClient: %v", err)
	}
	defer func() { _ = ac.Close(context.Background()) }()

	api := NewActionAPI(ac)
	ctx := context.Background()

	// 1. AdminService (API Tokens + custom protocols + notices + DDNS + reboot + WOL)
	toks, err := api.Admin().ListAPITokens(ctx)
	if err != nil || ikuaiapi.ActionInt(toks, "total") != 2 {
		t.Fatalf("ListAPITokens: err=%v res=%+v", err, toks)
	}
	if _, err := api.Admin().CreateAPIToken(ctx, APITokenCreateRequest{TagName: "", Permissions: "r"}); err == nil {
		t.Fatal("expected validation error for empty token tagname")
	}
	if _, err := api.Admin().CreateAPIToken(ctx, APITokenCreateRequest{TagName: "ci", Permissions: "rw", ExpiresAt: 30}); err != nil {
		t.Fatalf("CreateAPIToken: %v", err)
	}
	if _, err := api.Admin().DeleteAPIToken(ctx, []int{1, 2}); err != nil {
		t.Fatalf("DeleteAPIToken: %v", err)
	}
	if st, err := api.Admin().GetAPITokenStatus(ctx); err != nil || st.UserTotal != 2 {
		t.Fatalf("GetAPITokenStatus: err=%v st=%+v", err, st)
	}

	// 2. StorageService (file_mgmt + raid + appmarket + vrrp)
	files, err := api.Storage().ListFiles(ctx, "/")
	if err != nil || files["data"] == nil {
		t.Fatalf("ListFiles: err=%v res=%+v", err, files)
	}
	if _, err := api.Storage().CreateDir(ctx, "/disk", "backup"); err != nil {
		t.Fatalf("CreateDir: %v", err)
	}
	if _, err := api.Storage().VRRPPower(ctx, true); err != nil {
		t.Fatalf("VRRPPower: %v", err)
	}
	if _, err := api.Storage().AppMarketAction(ctx, "app1", "up"); err != nil {
		t.Fatalf("AppMarketAction: %v", err)
	}

	// 3. ToolsService (tcpdump + multicast + diagnostics)
	if _, err := api.Tools().ListCaptures(ctx); err != nil {
		t.Fatalf("ListCaptures: %v", err)
	}
	if _, err := api.Tools().GetMulticastConfig(ctx); err != nil {
		t.Fatalf("GetMulticastConfig: %v", err)
	}
	if _, err := api.Tools().StartPing(ctx, map[string]any{}); err == nil {
		t.Fatal("expected Ping host validation error")
	}
	if _, err := api.Tools().StartPing(ctx, map[string]any{"host": "1.1.1.1", "proto": "ipv4", "count": 4}); err != nil {
		t.Fatalf("StartPing: %v", err)
	}
	if _, err := api.Tools().StartTraceroute(ctx, map[string]any{"host": "1.1.1.1", "max": 5}); err != nil {
		t.Fatalf("StartTraceroute: %v", err)
	}
	if _, err := api.Tools().GetSpeedtestInfo(ctx); err != nil {
		t.Fatalf("GetSpeedtestInfo: %v", err)
	}
	if got := FileDownloadPath("https://10.10.30.254/", "/disk", "a b.txt"); !strings.Contains(got, "/Action/disk/download?path=/disk&filename=a%20b.txt") {
		t.Fatalf("unexpected download path: %q", got)
	}
}
