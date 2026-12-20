package service

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	ikuaiapi "github.com/zy84338719/ikuai-api"
)

func TestNetworkOpsServiceEndToEnd(t *testing.T) {
	var lastFunc, lastAction string
	mockRouter := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		var req struct {
			FuncName string         `json:"func_name"`
			Action   string         `json:"action"`
			Param    map[string]any `json:"param"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		lastFunc, lastAction = req.FuncName, req.Action
		switch req.FuncName {
		case "arp":
			if req.Action == "show" {
				_, _ = w.Write([]byte(`{"code":0,"results":{"total":2,"data":[{"id":1,"ip_addr":"10.10.30.26","mac":"00:15:5d:1e:1e:09","interface":"lan1","bind_type":"1"},{"id":2,"ip_addr":"10.10.30.29","mac":"aa:bb:cc:11:22:33","interface":"lan1","bind_type":"0"}]}}`))
				return
			}
			_, _ = w.Write([]byte(`{"code":0,"results":{"ok":true}}`))
		case "dns_replace":
			if req.Action == "show" {
				_, _ = w.Write([]byte(`{"code":0,"results":{"total":1,"data":[{"id":1,"tagname":"dns1","interface":"wan1","dns1":"119.29.29.29","dns2":"223.5.5.5","enabled":"yes"}]}}`))
				return
			}
			_, _ = w.Write([]byte(`{"code":0,"results":{"ok":true}}`))
		case "dhcp_server":
			if req.Action == "show" {
				_, _ = w.Write([]byte(`{"code":0,"results":{"data":[{"id":1,"tagname":"lan1","interface":"lan1","enabled":"yes","ip_addr":"10.10.30.254"}]}}`))
				return
			}
			_, _ = w.Write([]byte(`{"code":0,"results":{"ok":true}}`))
		case "monitor_app_flow":
			_, _ = w.Write([]byte(`{"code":0,"results":{"proto1_flow":[{"proto":"3000000:3499999","total":5223052601073}],"proto2_flow":[{"proto":"3100000:3149999","total":2500000000000}]}}`))
		case "webuser":
			if req.Action == "show" {
				_, _ = w.Write([]byte(`{"code":0,"results":{"total":1,"data":[{"id":1,"username":"admin","group_id":1,"sesstimeout":120}]}}`))
				return
			}
			_, _ = w.Write([]byte(`{"code":0,"results":{"ok":true}}`))
		case "register":
			_, _ = w.Write([]byte(`{"code":0,"results":{"data":[{"id":1,"code":"b2a3f3b4","comment":"MurphyStudio"}]}}`))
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

	netOps := NewActionAPI(ac).NetOps()
	ctx := context.Background()

	arpRes, err := netOps.ListARP(ctx, "")
	if err != nil || ikuaiapi.ActionInt(arpRes, "total") != 2 {
		t.Fatalf("ListARP: err=%v res=%+v", err, arpRes)
	}
	if _, err := netOps.ARPAction(ctx, "2", "up"); err != nil || lastFunc != "arp" || lastAction != "up" {
		t.Fatalf("ARPAction up: err=%v", err)
	}

	dnsRes, err := netOps.ListMultiLineDNS(ctx)
	if err != nil || ikuaiapi.ActionInt(dnsRes, "total") != 1 {
		t.Fatalf("ListMultiLineDNS: err=%v res=%+v", err, dnsRes)
	}
	if _, err := netOps.MultiLineDNSAction(ctx, "1", "down"); err != nil {
		t.Fatalf("MultiLineDNSAction: %v", err)
	}

	dhcpRes, err := netOps.ListDHCPServers(ctx)
	if err != nil || dhcpRes["data"] == nil {
		t.Fatalf("ListDHCPServers: err=%v", err)
	}
	if _, err := netOps.DHCPServerAction(ctx, "1", "up"); err != nil {
		t.Fatalf("DHCPServerAction: %v", err)
	}

	flowRes, err := netOps.GetAppFlowSummary(ctx)
	if err != nil || flowRes["proto1_flow"] == nil {
		t.Fatalf("GetAppFlowSummary: err=%v res=%+v", err, flowRes)
	}

	users, err := netOps.ListWebAdminUsers(ctx)
	if err != nil || ikuaiapi.ActionInt(users, "total") != 1 {
		t.Fatalf("ListWebAdminUsers: err=%v res=%+v", err, users)
	}
	if _, err := netOps.DeleteWebAdminUser(ctx, "2"); err != nil {
		t.Fatalf("DeleteWebAdminUser: %v", err)
	}

	cloud, err := netOps.GetCloudServiceBinding(ctx)
	if err != nil || cloud["data"] == nil {
		t.Fatalf("GetCloudServiceBinding: err=%v res=%+v", err, cloud)
	}
}
