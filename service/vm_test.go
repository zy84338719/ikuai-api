package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	ikuaiapi "github.com/zy84338719/ikuai-api"
)

func ioNopCloser(s string) io.ReadCloser {
	return io.NopCloser(bytes.NewBufferString(s))
}

func TestVMServiceEndToEnd(t *testing.T) {
	var forceValue float64
	var lastSnapAction string

	mockRouter := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		var req struct {
			FuncName string         `json:"func_name"`
			Action   string         `json:"action"`
			Param    map[string]any `json:"param"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		if req.FuncName != "qemu" {
			_, _ = w.Write([]byte(`{"code":3001,"message":"wrong func_name"}`))
			return
		}
		switch req.Action {
		case "show":
			switch req.Param["TYPE"] {
			case "total,data":
				_, _ = w.Write([]byte(`{"code":0,"results":{"total":1,"data":[{"id":1,"name":"jumpserver","status":1,"vnc_port":5901,"vnc_acl":1,"cpu_cores":4,"mem_size":4096}]}}`))
			case "snapshot":
				_, _ = w.Write([]byte(`{"code":0,"results":{"snapshot":[{"name":"init-snap","created_at":1797177722}]}}`))
			case "log":
				_, _ = w.Write([]byte(`{"code":0,"results":{"log":"boot ok"}}`))
			default:
				_, _ = w.Write([]byte(`{"code":0,"results":{"partlist":[{"f_name":"disk"}],"interface":[["lan1"]]}}`))
			}
		case "check_env":
			_, _ = w.Write([]byte(`{"code":0,"message":"Success"}`))
		case "snapshot":
			lastSnapAction, _ = req.Param["action"].(string)
			_, _ = w.Write([]byte(`{"code":0,"results":{"ok":true,"action":"` + lastSnapAction + `"}}`))
		case "down":
			if f, ok := req.Param["force"].(float64); ok {
				forceValue = f
			}
			_, _ = w.Write([]byte(`{"code":0,"results":{"ok":true}}`))
		case "up", "add", "edit", "del":
			_, _ = w.Write([]byte(`{"code":0,"results":{"ok":true}}`))
		default:
			_, _ = w.Write([]byte(`{"code":3001,"message":"bad action"}`))
		}
	}))
	defer mockRouter.Close()

	ac, err := ikuaiapi.NewActionClient(mockRouter.URL, ikuaiapi.WithActionTokenFallback("tok"))
	if err != nil {
		t.Fatalf("NewActionClient: %v", err)
	}
	defer func() { _ = ac.Close(context.Background()) }()

	api := NewActionAPI(ac)
	vm := api.VM(WithVMRestartDelay(0))
	ctx := context.Background()

	list, err := vm.List(ctx)
	if err != nil || list.Total != 1 || len(list.Items) != 1 || list.Items[0].Name != "jumpserver" || list.Items[0].VNCPort != 5901 {
		t.Fatalf("List unexpected: err=%v res=%+v", err, list)
	}
	if res, err := vm.Resources(ctx, "/"); err != nil || res["partlist"] == nil {
		t.Fatalf("Resources: err=%v res=%+v", err, res)
	}
	if _, err := vm.CheckEnv(ctx); err != nil {
		t.Fatalf("CheckEnv: %v", err)
	}
	if _, err := vm.Create(ctx, map[string]any{"name": "ubuntu-1"}); err != nil {
		t.Fatalf("Create: %v", err)
	}
	if _, err := vm.Update(ctx, "1", map[string]any{"mem_size": 8192}); err != nil {
		t.Fatalf("Update: %v", err)
	}
	if _, err := vm.ForceStop(ctx, "1"); err != nil || forceValue != 1 {
		t.Fatalf("ForceStop: err=%v force=%v", err, forceValue)
	}
	if _, err := vm.Restart(ctx, "1"); err != nil {
		t.Fatalf("Restart: %v", err)
	}
	if _, err := vm.ListSnapshots(ctx, "1"); err != nil {
		t.Fatalf("ListSnapshots: %v", err)
	}
	if _, err := vm.CreateSnapshot(ctx, "1", "pre-upgrade"); err != nil || lastSnapAction != "create" {
		t.Fatalf("CreateSnapshot: err=%v act=%q", err, lastSnapAction)
	}
	if _, err := vm.ApplySnapshot(ctx, "1", "pre-upgrade"); err != nil || lastSnapAction != "apply" {
		t.Fatalf("ApplySnapshot: err=%v act=%q", err, lastSnapAction)
	}
	if _, err := vm.DeleteSnapshot(ctx, "1", "pre-upgrade"); err != nil || lastSnapAction != "delete" {
		t.Fatalf("DeleteSnapshot: err=%v act=%q", err, lastSnapAction)
	}
	if _, err := vm.Logs(ctx, "1"); err != nil {
		t.Fatalf("Logs: %v", err)
	}
	info, err := vm.ConsoleInfo(ctx, "1", "10.10.30.254")
	if err != nil || info.VNCURL != "https://10.10.30.254/vnc/index.html?5901" {
		t.Fatalf("ConsoleInfo unexpected: err=%v info=%+v", err, info)
	}
	if _, err := vm.ConsoleInfo(ctx, "999", "10.10.30.254"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound for missing VM, got %v", err)
	}
	if _, err := vm.Delete(ctx, "1"); err != nil {
		t.Fatalf("Delete: %v", err)
	}

	// Validation errors use 4900 -> HTTP 400.
	if _, err := vm.Create(ctx, map[string]any{}); err == nil {
		t.Fatal("expected validation error when name missing")
	} else if biz, ok := ikuaiapi.AsBizError(err); !ok || biz.BizCode != 4900 || ikuaiapi.StatusFor(biz.BizCode, 0) != 400 {
		t.Fatalf("expected 4900/400 BizError, got %v", biz)
	}
}

func TestVMServiceWithActionCallerFunc(t *testing.T) {
	var seenFunc, seenAction string
	vm := NewVMService(ActionCallerFunc(func(_ context.Context, funcName, action string, param any) (json.RawMessage, error) {
		seenFunc, seenAction = funcName, action
		return json.RawMessage(`{"code":0,"results":{"data":[{"id":2,"name":"adGuard","status":0,"vnc_port":5902}]}}`), nil
	}))
	list, err := vm.List(context.Background())
	if err != nil {
		t.Fatalf("List via adapter: %v", err)
	}
	if seenFunc != "qemu" || seenAction != "show" || len(list.Items) != 1 || list.Items[0].Name != "adGuard" {
		t.Fatalf("unexpected adapter call: %s/%s %+v", seenFunc, seenAction, list)
	}
	if !strings.Contains(list.Items[0].Name, "adGuard") {
		t.Fatal("unexpected vm name")
	}
}
