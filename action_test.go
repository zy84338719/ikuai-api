package ikuaiapi

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	oekerrors "github.com/oekit/pkg/errors"
)

func TestActionClientAutoLoginAnd1008Retry(t *testing.T) {
	const secretPass = "SuperSecretRouterPass!2026"
	var logins int32
	var calls int32
	var expiredOnce int32

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/Action/login":
			atomic.AddInt32(&logins, 1)
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Fatalf("decode login body: %v", err)
			}
			passRaw, _ := base64.StdEncoding.DecodeString(body["pass"].(string))
			if body["username"] != "admin" ||
				body["passwd"] != md5HexLower(secretPass) ||
				string(passRaw) != actionLoginSalt+secretPass {
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte(`{"code":1002,"message":"bad credentials"}`))
				return
			}
			http.SetCookie(w, &http.Cookie{Name: "sess_key", Value: "sess_valid", Path: "/"})
			_, _ = w.Write([]byte(`{"code":0,"message":"成功","Result":10000}`))
		case "/Action/call":
			atomic.AddInt32(&calls, 1)
			c, err := r.Cookie("sess_key")
			if err != nil || c.Value != "sess_valid" {
				_, _ = w.Write([]byte(`{"code":1008,"message":"会话已过期"}`))
				return
			}
			if atomic.CompareAndSwapInt32(&expiredOnce, 0, 1) {
				_, _ = w.Write([]byte(`{"code":1008,"message":"会话已过期"}`))
				return
			}
			// Also exercise SanitizeNil on firmware-emitted bare nil.
			_, _ = w.Write([]byte(`{"code":0,"message":"Success","results":{"data":[{"id":1,"name":"jumpserver","extra":nil}]}}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	c, err := NewClient(srv.URL,
		WithToken("tok-123"),
		WithWebCredentials("admin", secretPass),
		WithRawMode(true),
	)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	defer func() { _ = c.Close(nil) }() // nil-ctx safe

	ac := c.ActionClient()
	if !ac.HasWebCredentials() {
		t.Fatal("expected HasWebCredentials() == true")
	}
	if ac.BaseHost() != "127.0.0.1" {
		t.Fatalf("unexpected BaseHost: %q", ac.BaseHost())
	}

	raw, err := ac.CallAction(nil, "qemu", "show", map[string]any{"TYPE": "total,data"})
	if err != nil {
		t.Fatalf("CallAction failed: %v", err)
	}
	if !strings.Contains(string(raw), "jumpserver") {
		t.Fatalf("unexpected payload: %s", string(raw))
	}
	if got := atomic.LoadInt32(&logins); got != 2 {
		t.Fatalf("expected 2 logins (initial + 1008 refresh), got %d", got)
	}
	if got := atomic.LoadInt32(&calls); got != 2 {
		t.Fatalf("expected 2 calls, got %d", got)
	}
}

func TestActionClientConcurrentCallsRaceSafe(t *testing.T) {
	var logins int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/Action/login" {
			atomic.AddInt32(&logins, 1)
			http.SetCookie(w, &http.Cookie{Name: "sess_key", Value: "ok", Path: "/"})
			_, _ = w.Write([]byte(`{"code":0}`))
			return
		}
		_, _ = w.Write([]byte(`{"code":0,"results":{"status":"ok"}}`))
	}))
	defer srv.Close()

	ac, err := NewActionClient(srv.URL, WithActionCredentials("admin", "pw"))
	if err != nil {
		t.Fatalf("NewActionClient: %v", err)
	}
	defer func() { _ = ac.Close(context.Background()) }()

	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := ac.CallAction(context.Background(), "docker_server", "show", map[string]any{"TYPE": "overview"}); err != nil {
				t.Errorf("concurrent CallAction failed: %v", err)
			}
		}()
	}
	wg.Wait()

	if got := atomic.LoadInt32(&logins); got != 1 {
		t.Fatalf("expected exactly 1 login under concurrency, got %d", got)
	}
}

func TestActionClientDryRunAndValidation(t *testing.T) {
	ac, err := NewActionClient("https://192.168.1.1", WithActionDryRun(true))
	if err != nil {
		t.Fatalf("NewActionClient: %v", err)
	}
	raw, err := ac.Call(context.Background(), "docker_container", "show", map[string]any{"TYPE": "data"})
	if err != nil {
		t.Fatalf("dry-run Call failed: %v", err)
	}
	if !strings.Contains(string(raw), `"dry_run":true`) || !strings.Contains(string(raw), `"func_name":"docker_container"`) {
		t.Fatalf("unexpected dry-run output: %s", string(raw))
	}

	if _, err := ac.CallAction(context.Background(), "", "show", nil); err == nil {
		t.Fatal("expected validation error for empty func_name")
	}
	if _, err := NewActionClient(""); err != ErrNotConfigured {
		t.Fatalf("expected ErrNotConfigured, got %v", err)
	}
	if _, err := NewActionClient("https://192.168.1.1", WithActionHTTPClient(nil)); err != ErrNilHTTPClient {
		t.Fatalf("expected ErrNilHTTPClient, got %v", err)
	}

	noCreds, err := NewActionClient("https://192.168.1.1")
	if err != nil {
		t.Fatalf("NewActionClient: %v", err)
	}
	if err := noCreds.Login(context.Background()); !oekerrors.Is(err, ErrActionCredentialsRequired) {
		t.Fatalf("expected ErrActionCredentialsRequired, got %v", err)
	}
}

func TestActionEnvelopeAndExtractors(t *testing.T) {
	// Success envelope with results.
	okRaw := json.RawMessage(`{"code":0,"message":"Success","results":{"total":1,"data":[{"id":7,"name":"vm1","containers":{}}]}}`)
	if err := ParseActionEnvelope(okRaw); err != nil {
		t.Fatalf("expected nil error on code=0, got %v", err)
	}
	if err := ParseActionEnvelope(json.RawMessage(`{"code":20000,"message":"ok"}`)); err != nil {
		t.Fatalf("expected nil error on code=20000, got %v", err)
	}

	// Error envelope carries oekit BizError.
	err := ParseActionEnvelope(json.RawMessage(`{"code":10014,"message":"forbidden","details":[{"field":"perm","msg":"denied"}]}`))
	if err == nil {
		t.Fatal("expected error on code=10014")
	}
	var apiErr *APIError
	if !oekerrors.As(err, &apiErr) || !apiErr.IsPermissionFailure() {
		t.Fatalf("expected permission APIError, got %T %v", err, err)
	}
	if _, ok := oekerrors.AsBizError(err); !ok {
		t.Fatal("expected oekerrors.AsBizError to recognize Action envelope error")
	}

	// Unwrap & list extraction with empty-object quirk.
	unwrapped := UnwrapActionResults(okRaw)
	if ActionInt(unwrapped, "total") != 1 {
		t.Fatalf("unexpected total: %+v", unwrapped)
	}
	items := ExtractActionList(okRaw, "data")
	if len(items) != 1 || ActionString(items[0], "name") != "vm1" {
		t.Fatalf("unexpected items: %+v", items)
	}
	// Empty slice returns non-nil empty slice (not nil).
	empty := ExtractActionList(json.RawMessage(`{"code":0,"results":{"data":{}}}`), "data")
	if empty == nil || len(empty) != 0 {
		t.Fatalf("expected non-nil empty slice, got %#v", empty)
	}
}

func TestActionErrorRedaction(t *testing.T) {
	if got := redactActionError("login failed: password=hunter2"); strings.Contains(got, "hunter2") {
		t.Fatalf("password leaked in error: %q", got)
	}
}

func TestDefaultTransportConnectionPool(t *testing.T) {
	tr := newDefaultTransport(true)
	if !tr.TLSClientConfig.InsecureSkipVerify || tr.MaxIdleConnsPerHost < 16 || tr.IdleConnTimeout <= 0 {
		t.Fatalf("unexpected transport pool settings: %+v", tr)
	}
}
