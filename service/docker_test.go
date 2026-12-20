package service

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	ikuaiapi "github.com/zy84338719/ikuai-api"
)

func TestDockerHelpers(t *testing.T) {
	repo, ns, name, tag := SplitImageRef("gdy666/lucky:latest")
	if repo != "gdy666/lucky" || ns != "gdy666" || name != "lucky" || tag != "latest" {
		t.Fatalf("unexpected split: %q %q %q %q", repo, ns, name, tag)
	}
	repo, ns, name, tag = SplitImageRef("nginx:1.27")
	if repo != "nginx" || ns != "library" || name != "nginx" || tag != "1.27" {
		t.Fatalf("unexpected library split: %q %q %q %q", repo, ns, name, tag)
	}

	if got := EncodeDockerString("-c /etc/app.conf"); got != "-c%20/etc/app.conf" {
		t.Fatalf("unexpected encode: %q", got)
	}
	if got := EncodeDockerString("-c%20/etc/app.conf"); got != "-c%20/etc/app.conf" {
		t.Fatalf("must not double-encode %%20: %q", got)
	}
	if NormalizeDigest("sha256:ABCD1234") != "abcd1234" {
		t.Fatal("unexpected NormalizeDigest")
	}

	p1, n1, s1, ok1 := ParseSemverTag("1.37.5")
	p2, n2, s2, ok2 := ParseSemverTag("1.37.6")
	if !ok1 || !ok2 || p1 != p2 || s1 != s2 || CompareNumericSemver(n2, n1) <= 0 {
		t.Fatalf("semver compare failed: %v vs %v", n1, n2)
	}
	if _, _, sAlp, _ := ParseSemverTag("1.37.6-alpine"); sAlp == s1 {
		t.Fatal("expected distinct suffix for alpine variant")
	}
	if _, _, _, ok := ParseSemverTag("latest"); ok {
		t.Fatal("expected latest to be ignored")
	}
	_, na, _, _ := ParseSemverTag("2.9.0")
	_, nb, _, _ := ParseSemverTag("2.10.0")
	if CompareNumericSemver(nb, na) <= 0 {
		t.Fatal("expected 2.10.0 > 2.9.0")
	}
}

func TestDockerServiceEndToEnd(t *testing.T) {
	var lastEncodedCmd string
	var lastComposeLogStop int
	var dockerStopped, dockerUp int

	mockRouter := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		var req struct {
			FuncName string         `json:"func_name"`
			Action   string         `json:"action"`
			Param    map[string]any `json:"param"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		switch req.FuncName {
		case "docker":
			_, _ = w.Write([]byte(`{"code":0,"results":{"docker_status":1,"status":1}}`))
		case "docker_server":
			switch req.Action {
			case "show":
				if req.Param["TYPE"] == "data" {
					_, _ = w.Write([]byte(`{"code":0,"results":{"docker_server":{"autostart":"yes","mirror_url":"https://docker.1ms.run"}}}`))
					return
				}
				if req.Param["TYPE"] == "disks" {
					_, _ = w.Write([]byte(`{"code":0,"results":{"disks":[{"partition":"/mnt/disk1","available":460}]}}`))
					return
				}
				_, _ = w.Write([]byte(`{"code":0,"results":{"version":"28.3.3","containers":2,"images":5}}`))
			case "save":
				_, _ = w.Write([]byte(`{"code":0,"results":{"saved":true}}`))
			case "down":
				dockerStopped++
				_, _ = w.Write([]byte(`{"code":0,"results":{"state":"stopped"}}`))
			case "up":
				dockerUp++
				_, _ = w.Write([]byte(`{"code":0,"results":{"state":"running"}}`))
			}
		case "docker_container":
			switch req.Action {
			case "show":
				_, _ = w.Write([]byte(`{"code":0,"results":{"data":[{"id":"c1","name":"lucky","image":"gdy666/lucky:1.37.5","state":"running"}]}}`))
			case "add":
				lastEncodedCmd, _ = req.Param["cmd"].(string)
				_, _ = w.Write([]byte(`{"code":0,"results":{"id":"c2"}}`))
			case "down", "up":
				_, _ = w.Write([]byte(`{"code":0,"results":{"ok":true}}`))
			default:
				_, _ = w.Write([]byte(`{"code":0,"results":{"ok":true}}`))
			}
		case "docker_image":
			switch req.Action {
			case "show":
				if req.Param["TYPE"] == "data" {
					_, _ = w.Write([]byte(`{"code":0,"results":{"data":[{"name":"gdy666/lucky","tag":"1.37.5","id":"sha256:aaaa","container_count":1}]}}`))
					return
				}
				if req.Param["TYPE"] == "image" {
					_, _ = w.Write([]byte(`{"code":0,"results":{"image":{"list":[{"name":"gdy666/lucky"}]}}}`))
					return
				}
				_, _ = w.Write([]byte(`{"code":0,"results":{"tag_list":[{"name":"latest"}]}}`))
			default:
				_, _ = w.Write([]byte(`{"code":0,"results":{"ok":true}}`))
			}
		case "docker_network":
			if req.Action == "show" {
				_, _ = w.Write([]byte(`{"code":0,"results":{"data":[{"id":"net1","name":"doc_app_default","containers":["lucky"]}]}}`))
				return
			}
			_, _ = w.Write([]byte(`{"code":0,"results":{"ok":true}}`))
		case "docker_compose":
			if req.Action == "show" && req.Param["TYPE"] == "log" {
				if v, ok := req.Param["stoptime"].(float64); ok {
					lastComposeLogStop = int(v)
				}
				_, _ = w.Write([]byte(`{"code":0,"results":{"log":"ok"}}`))
				return
			}
			_, _ = w.Write([]byte(`{"code":0,"results":{"data":[]}}`))
		default:
			_, _ = w.Write([]byte(`{"code":3001,"message":"unknown func"}`))
		}
	}))
	defer mockRouter.Close()

	ac, err := ikuaiapi.NewActionClient(mockRouter.URL, ikuaiapi.WithActionTokenFallback("tok"))
	if err != nil {
		t.Fatalf("NewActionClient: %v", err)
	}
	defer func() { _ = ac.Close(context.Background()) }()

	api := NewActionAPI(ac)
	dkr := api.Docker()
	if dkr == nil {
		t.Fatal("expected non-nil DockerService")
	}

	ctx := context.Background()
	if st, err := dkr.Status(ctx); err != nil || st["docker_status"] != float64(1) {
		t.Fatalf("Status: %v %+v", err, st)
	}
	if ov, err := dkr.Overview(ctx); err != nil || ov["version"] != "28.3.3" {
		t.Fatalf("Overview: %v %+v", err, ov)
	}
	if srvSet, err := dkr.ServerSettings(ctx); err != nil || srvSet["settings"] == nil || srvSet["disks"] == nil {
		t.Fatalf("ServerSettings: %v %+v", err, srvSet)
	}
	if _, err := dkr.ServerPower(ctx, "down"); err != nil {
		t.Fatalf("ServerPower down: %v", err)
	}
	if _, err := dkr.ServerPower(ctx, "up"); err != nil {
		t.Fatalf("ServerPower up: %v", err)
	}
	if dockerStopped != 1 || dockerUp != 1 {
		t.Fatalf("expected 1 down & 1 up, got %d/%d", dockerStopped, dockerUp)
	}

	if _, err := dkr.CreateContainer(ctx, map[string]any{"name": "app", "cmd": "-c /app.conf"}); err != nil {
		t.Fatalf("CreateContainer: %v", err)
	}
	if lastEncodedCmd != "-c%20/app.conf" {
		t.Fatalf("expected encoded cmd, got %q", lastEncodedCmd)
	}
	if _, err := dkr.ContainerAction(ctx, "c1", "restart"); err != nil {
		t.Fatalf("ContainerAction restart: %v", err)
	}

	// In-use protections return Conflict / Code 1005 / ErrResourceInUse.
	if _, err := dkr.DeleteImage(ctx, DockerImageDeleteRequest{Namespace: "gdy666", Name: "lucky", Tag: "1.37.5"}); err == nil {
		t.Fatal("expected in-use error for image")
	} else {
		if !errors.Is(err, ErrResourceInUse) {
			t.Fatalf("expected errors.Is(err, ErrResourceInUse), got %v", err)
		}
		if apiErr, ok := err.(*ikuaiapi.APIError); !ok || !apiErr.IsConflict() || apiErr.Code != 1005 {
			t.Fatalf("expected Conflict APIError code 1005, got %T %v", err, err)
		}
	}
	if _, err := dkr.DeleteNetwork(ctx, "net1"); !errors.Is(err, ErrResourceInUse) {
		t.Fatalf("expected errors.Is(err, ErrResourceInUse) for network, got %v", err)
	}

	// Pull preflight against mock upstream HTTP client.
	upstream404 := &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: http.StatusNotFound, Body: http.NoBody, Header: make(http.Header)}, nil
		}),
	}
	dkrStrict := NewDockerService(ac, WithDockerUpstreamHTTPClient(upstream404))
	if _, err := dkrStrict.PullImage(ctx, DockerImagePullRequest{Image: "gdy666/lucky:no-such-tag"}); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("expected tag preflight rejection, got %v", err)
	}

	// Compose logs pass stoptime.
	if _, err := dkr.GetComposeLogs(ctx, "cmp1", 15); err != nil || lastComposeLogStop == 0 {
		t.Fatalf("GetComposeLogs failed: err=%v stop=%d", err, lastComposeLogStop)
	}

	// CheckUpdates with mock upstream returning newer semver 1.37.6.
	upstreamUpdate := &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			if strings.Contains(req.URL.Host, "auth.docker.io") {
				return jsonResp(http.StatusOK, `{"token":"t1"}`), nil
			}
			if strings.Contains(req.URL.Path, "/tags") {
				return jsonResp(http.StatusOK, `{"results":[{"name":"1.37.5"},{"name":"1.37.6"}]}`), nil
			}
			return jsonResp(http.StatusOK, `{"config":{"digest":"sha256:aaaa"}}`), nil
		}),
	}
	dkrUpd := NewDockerService(ac, WithDockerUpstreamHTTPClient(upstreamUpdate))
	rep, err := dkrUpd.CheckUpdates(ctx)
	if err != nil {
		t.Fatalf("CheckUpdates: %v", err)
	}
	if rep.UpdatableCount != 1 || len(rep.Items) != 1 || rep.Items[0].SuggestedTag != "1.37.6" {
		t.Fatalf("unexpected CheckUpdates report: %+v", rep)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func jsonResp(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       ioNopCloser(body),
	}
}
