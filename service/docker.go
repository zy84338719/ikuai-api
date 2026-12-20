package service

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	ikuaiapi "github.com/zy84338719/ikuai-api"
)

// DockerServiceOption configures a DockerService instance.
type DockerServiceOption func(*DockerService)

// WithDockerUpstreamHTTPClient sets the HTTP client used for upstream OCI
// manifest digests, semver tag lookup, and pull preflight checks.
func WithDockerUpstreamHTTPClient(h *http.Client) DockerServiceOption {
	return func(s *DockerService) {
		if h != nil {
			s.upstreamHTTP = h
		}
	}
}

// WithDockerSkipTagPreflight disables the upstream registry HEAD probe before
// calling docker_image.install.
func WithDockerSkipTagPreflight(skip bool) DockerServiceOption {
	return func(s *DockerService) {
		s.skipTagPreflight = skip
	}
}

// DockerService provides typed, standardized access to iKuai 4.0's native
// Docker modules (docker, docker_server, docker_container, docker_image,
// docker_network, docker_compose) over root /Action/call.
type DockerService struct {
	caller           ActionCaller
	upstreamHTTP     *http.Client
	skipTagPreflight bool
}

// NewDockerService builds a DockerService backed by any ActionCaller (such as
// *ikuaiapi.ActionClient or an Agent proxy adapter).
func NewDockerService(caller ActionCaller, opts ...DockerServiceOption) *DockerService {
	s := &DockerService{
		caller:       caller,
		upstreamHTTP: &http.Client{Timeout: 8 * time.Second},
	}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

// Docker returns the typed Docker service backed by the APIClient's web
// session (configured via ikuaiapi.WithWebCredentials).
func (a *APIClient) Docker(opts ...DockerServiceOption) *DockerService {
	if a == nil || a.client == nil {
		return nil
	}
	return NewDockerService(a.client.ActionClient(), opts...)
}

// ── Pure iKuai Docker encoding & reference helpers ───────────────────────────

// EncodeDockerString encodes user-supplied strings (cmd, env, mounts, ports)
// using iKuai 4.0's reversible character substitution without double-encoding
// existing %XX sequences.
func EncodeDockerString(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if ch == '%' && i+2 < len(s) && isHexByte(s[i+1]) && isHexByte(s[i+2]) {
			b.WriteString(strings.ToUpper(s[i : i+3]))
			i += 2
			continue
		}
		switch ch {
		case '%':
			b.WriteString("%25")
		case ' ':
			b.WriteString("%20")
		case '"':
			b.WriteString("%22")
		case '`':
			b.WriteString("%60")
		case '$':
			b.WriteString("%24")
		case '&':
			b.WriteString("%26")
		case ';':
			b.WriteString("%3B")
		case '\\':
			b.WriteString("%5C")
		case '|':
			b.WriteString("%7C")
		case '\'':
			b.WriteString("%27")
		default:
			b.WriteByte(ch)
		}
	}
	return b.String()
}

func isHexByte(b byte) bool {
	return (b >= '0' && b <= '9') || (b >= 'a' && b <= 'f') || (b >= 'A' && b <= 'F')
}

// SplitImageRef parses "namespace/name:tag" following iKuai 4.0 docker_image
// conventions (default namespace "library", default tag "latest").
func SplitImageRef(raw string) (repo, namespace, name, tag string) {
	s := strings.TrimSpace(raw)
	tag = "latest"
	if idx := strings.LastIndex(s, ":"); idx > 0 && !strings.Contains(s[idx:], "/") {
		tag = s[idx+1:]
		s = s[:idx]
	}
	if s == "" {
		return "", "library", "", tag
	}
	if slash := strings.LastIndex(s, "/"); slash >= 0 {
		namespace = s[:slash]
		name = s[slash+1:]
	} else {
		namespace = "library"
		name = s
	}
	return s, namespace, name, tag
}

func normalizeContainerPayload(req map[string]any) {
	for _, key := range []string{"cmd", "env", "mounts", "ports"} {
		if val, ok := req[key].(string); ok && val != "" {
			req[key] = EncodeDockerString(val)
		}
	}
}

// ── Request structs ──────────────────────────────────────────────────────────

// DockerImagePullRequest specifies a Docker image pull request.
type DockerImagePullRequest struct {
	Image         string `json:"image,omitempty"`
	Namespace     string `json:"namespace,omitempty"`
	Name          string `json:"name,omitempty"`
	Tag           string `json:"tag,omitempty"`
	ImageLogo     string `json:"image_logo,omitempty"`
	SkipPreflight bool   `json:"skip_preflight,omitempty"`
}

// DockerImageDeleteRequest specifies an image deletion request.
type DockerImageDeleteRequest struct {
	Namespace string `json:"namespace,omitempty"`
	Name      string `json:"name,omitempty"`
	Tag       string `json:"tag,omitempty"`
	ID        string `json:"id,omitempty"`
}

// DockerNetworkCreateRequest specifies a Docker bridge/macvlan network create.
type DockerNetworkCreateRequest struct {
	Name     string `json:"name"`
	Subnet   string `json:"subnet,omitempty"`
	Gateway  string `json:"gateway,omitempty"`
	Subnet6  string `json:"subnet6,omitempty"`
	Gateway6 string `json:"gateway6,omitempty"`
	Comment  string `json:"comment,omitempty"`
}

// ── Plugin & Docker Server (docker / docker_server) ──────────────────────────

// Status queries the Docker plugin install and runtime status (docker.show).
func (s *DockerService) Status(ctx context.Context) (map[string]any, error) {
	raw, err := callAction(ctx, s.caller, "docker", "show", map[string]any{"TYPE": "docker_status,status"})
	if err != nil {
		return nil, err
	}
	return ikuaiapi.UnwrapActionResults(raw), nil
}

// Install installs the iKuai 4.0 Docker plugin from srcDir (docker.install).
func (s *DockerService) Install(ctx context.Context, srcDir string) (map[string]any, error) {
	raw, err := callAction(ctx, s.caller, "docker", "install", map[string]any{"src_dir": strings.TrimSpace(srcDir)})
	if err != nil {
		return nil, err
	}
	return ikuaiapi.UnwrapActionResults(raw), nil
}

// Overview returns Docker runtime overview metrics (docker_server.show TYPE=overview).
func (s *DockerService) Overview(ctx context.Context) (map[string]any, error) {
	raw, err := callAction(ctx, s.caller, "docker_server", "show", map[string]any{"TYPE": "overview"})
	if err != nil {
		return nil, err
	}
	return ikuaiapi.UnwrapActionResults(raw), nil
}

// ServerSettings returns both docker_server configuration ("settings") and
// available storage partitions ("disks").
func (s *DockerService) ServerSettings(ctx context.Context) (map[string]any, error) {
	cfgRaw, err := callAction(ctx, s.caller, "docker_server", "show", map[string]any{"TYPE": "data"})
	if err != nil {
		return nil, err
	}
	disksRaw, err := callAction(ctx, s.caller, "docker_server", "show", map[string]any{"TYPE": "disks"})
	if err != nil {
		return nil, err
	}
	if isDryRunPayload(cfgRaw) {
		return ikuaiapi.UnwrapActionResults(cfgRaw), nil
	}
	return map[string]any{
		"settings": ikuaiapi.UnwrapActionResults(cfgRaw),
		"disks":    ikuaiapi.UnwrapActionResults(disksRaw),
	}, nil
}

// SaveServerSettings persists docker_server configuration (docker_server.save).
func (s *DockerService) SaveServerSettings(ctx context.Context, cfg map[string]any) (map[string]any, error) {
	raw, err := callAction(ctx, s.caller, "docker_server", "save", cfg)
	if err != nil {
		return nil, err
	}
	return ikuaiapi.UnwrapActionResults(raw), nil
}

// ServerPower starts ("up") or stops ("down") the Docker daemon.
func (s *DockerService) ServerPower(ctx context.Context, action string) (map[string]any, error) {
	act := strings.ToLower(strings.TrimSpace(action))
	if act != "up" && act != "down" {
		return nil, ikuaiapi.NewError("action must be up or down", ikuaiapi.WithCode(4900))
	}
	raw, err := callAction(ctx, s.caller, "docker_server", act, map[string]any{})
	if err != nil {
		return nil, err
	}
	return ikuaiapi.UnwrapActionResults(raw), nil
}

// ── Containers (docker_container) ────────────────────────────────────────────

// ListContainers returns all managed Docker containers (docker_container.show TYPE=data).
func (s *DockerService) ListContainers(ctx context.Context) (map[string]any, error) {
	raw, err := callAction(ctx, s.caller, "docker_container", "show", map[string]any{"TYPE": "data"})
	if err != nil {
		return nil, err
	}
	return ikuaiapi.UnwrapActionResults(raw), nil
}

// FormMeta returns available images, networks, and memory for container forms
// (docker_container.show TYPE=image,network,memavailable).
func (s *DockerService) FormMeta(ctx context.Context) (map[string]any, error) {
	raw, err := callAction(ctx, s.caller, "docker_container", "show", map[string]any{"TYPE": "image,network,memavailable"})
	if err != nil {
		return nil, err
	}
	return ikuaiapi.UnwrapActionResults(raw), nil
}

// InspectContainer returns both inspect metadata ("inspect") and live resource
// usage ("stats") for the given container ID.
func (s *DockerService) InspectContainer(ctx context.Context, id string) (map[string]any, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, ikuaiapi.NewError("container id is required", ikuaiapi.WithCode(4900))
	}
	raw, err := callAction(ctx, s.caller, "docker_container", "show", map[string]any{"TYPE": "inspect", "id": id})
	if err != nil {
		return nil, err
	}
	stats, _ := callAction(ctx, s.caller, "docker_container", "show", map[string]any{"TYPE": "source_used", "id": id})
	var inspectVal, statsVal any
	_ = json.Unmarshal(raw, &inspectVal)
	if len(stats) > 0 {
		_ = json.Unmarshal(stats, &statsVal)
	}
	return map[string]any{
		"inspect": inspectVal,
		"stats":   statsVal,
	}, nil
}

// ContainerLogs returns logs for container id over the past sinceMinutes
// (default 30 minutes, capped at 1440).
func (s *DockerService) ContainerLogs(ctx context.Context, id string, sinceMinutes int) (map[string]any, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, ikuaiapi.NewError("container id is required", ikuaiapi.WithCode(4900))
	}
	if sinceMinutes <= 0 || sinceMinutes > 1440 {
		sinceMinutes = 30
	}
	now := time.Now().Unix()
	raw, err := callAction(ctx, s.caller, "docker_container", "show", map[string]any{
		"TYPE":      "log",
		"id":        id,
		"starttime": now - int64(sinceMinutes)*60,
		"endtime":   now,
	})
	if err != nil {
		return nil, err
	}
	return ikuaiapi.UnwrapActionResults(raw), nil
}

// CreateContainer registers a new Docker container (docker_container.add),
// encoding iKuai's cmd/env/mounts/ports fields automatically.
func (s *DockerService) CreateContainer(ctx context.Context, spec map[string]any) (map[string]any, error) {
	req := cloneMap(spec)
	normalizeContainerPayload(req)
	raw, err := callAction(ctx, s.caller, "docker_container", "add", req)
	if err != nil {
		return nil, err
	}
	return ikuaiapi.UnwrapActionResults(raw), nil
}

// UpdateContainer edits an existing Docker container (docker_container.update).
func (s *DockerService) UpdateContainer(ctx context.Context, id string, spec map[string]any) (map[string]any, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, ikuaiapi.NewError("container id is required", ikuaiapi.WithCode(4900))
	}
	req := cloneMap(spec)
	req["id"] = id
	normalizeContainerPayload(req)
	raw, err := callAction(ctx, s.caller, "docker_container", "update", req)
	if err != nil {
		return nil, err
	}
	return ikuaiapi.UnwrapActionResults(raw), nil
}

// ContainerAction executes "up", "down", "del", "export", or "restart" on a
// container. Restart performs down followed by up after a brief settle window.
func (s *DockerService) ContainerAction(ctx context.Context, id, action string) (map[string]any, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, ikuaiapi.NewError("container id is required", ikuaiapi.WithCode(4900))
	}
	act := strings.ToLower(strings.TrimSpace(action))
	switch act {
	case "up", "down", "del", "export":
		raw, err := callAction(ctx, s.caller, "docker_container", act, map[string]any{"id": id})
		if err != nil {
			return nil, err
		}
		return ikuaiapi.UnwrapActionResults(raw), nil
	case "restart":
		downRaw, err := callAction(ctx, s.caller, "docker_container", "down", map[string]any{"id": id})
		if err != nil {
			return nil, err
		}
		if isDryRunPayload(downRaw) {
			return ikuaiapi.UnwrapActionResults(downRaw), nil
		}
		time.Sleep(600 * time.Millisecond)
		raw, err := callAction(ctx, s.caller, "docker_container", "up", map[string]any{"id": id})
		if err != nil {
			return nil, err
		}
		return ikuaiapi.UnwrapActionResults(raw), nil
	default:
		return nil, ikuaiapi.NewError("unsupported container action: "+act, ikuaiapi.WithCode(4900))
	}
}

// ── Images (docker_image) ────────────────────────────────────────────────────

// ListImages returns all local Docker images (docker_image.show TYPE=data).
func (s *DockerService) ListImages(ctx context.Context) (map[string]any, error) {
	raw, err := callAction(ctx, s.caller, "docker_image", "show", map[string]any{"TYPE": "data"})
	if err != nil {
		return nil, err
	}
	return ikuaiapi.UnwrapActionResults(raw), nil
}

// SearchImages searches Docker Hub images via the router (docker_image.show TYPE=image).
func (s *DockerService) SearchImages(ctx context.Context, keyword string, page, pageSize int) (map[string]any, error) {
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 30
	}
	raw, err := callAction(ctx, s.caller, "docker_image", "show", map[string]any{
		"TYPE":      "image",
		"page":      page,
		"page_size": pageSize,
		"keyword":   strings.TrimSpace(keyword),
	})
	if err != nil {
		return nil, err
	}
	return ikuaiapi.UnwrapActionResults(raw), nil
}

// ListImageTags lists available tags for an image on Docker Hub via the router
// (docker_image.show TYPE=tag). Pass either ref ("ns/name:tag") or namespace+name.
func (s *DockerService) ListImageTags(ctx context.Context, ref, namespace, name string, page, pageSize int) (map[string]any, error) {
	ref = strings.TrimSpace(ref)
	ns := strings.TrimSpace(namespace)
	imgName := strings.TrimSpace(name)
	if ref != "" && (ns == "" || imgName == "") {
		_, ns, imgName, _ = SplitImageRef(ref)
	}
	if imgName == "" {
		return nil, ikuaiapi.NewError("image or name is required", ikuaiapi.WithCode(4900))
	}
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 100
	}
	raw, err := callAction(ctx, s.caller, "docker_image", "show", map[string]any{
		"TYPE":      "tag",
		"name":      imgName,
		"namespace": ns,
		"page":      page,
		"page_size": pageSize,
	})
	if err != nil {
		return nil, err
	}
	return ikuaiapi.UnwrapActionResults(raw), nil
}

// PullImage pulls a Docker image via docker_image.install, auto-splitting Image
// when Name is omitted and optionally verifying upstream tag existence first.
func (s *DockerService) PullImage(ctx context.Context, req DockerImagePullRequest) (map[string]any, error) {
	ns := strings.TrimSpace(req.Namespace)
	name := strings.TrimSpace(req.Name)
	tag := strings.TrimSpace(req.Tag)
	logo := strings.TrimSpace(req.ImageLogo)

	if name == "" {
		repo, parsedNS, parsedName, parsedTag := SplitImageRef(req.Image)
		if parsedName == "" {
			return nil, ikuaiapi.NewError("image or name is required", ikuaiapi.WithCode(4900))
		}
		ns = parsedNS
		name = parsedName
		if tag == "" {
			tag = parsedTag
		}
		if tag != "" && repo != "" && !s.skipTagPreflight && !req.SkipPreflight {
			if exists, checked := s.ProbeUpstreamTagExists(ctx, repo, tag); checked && !exists {
				return nil, ikuaiapi.NewError(
					fmt.Sprintf("upstream registry tag not found: %s:%s", repo, tag),
					ikuaiapi.WithCode(4900),
					ikuaiapi.WithHTTPStatus(http.StatusBadRequest),
				)
			}
		}
	}
	if ns == "" {
		ns = "library"
	}
	if tag == "" {
		tag = "latest"
	}
	raw, err := callAction(ctx, s.caller, "docker_image", "install", map[string]any{
		"namespace":  ns,
		"name":       name,
		"tag":        tag,
		"image_logo": logo,
	})
	if err != nil {
		return nil, err
	}
	return ikuaiapi.UnwrapActionResults(raw), nil
}

// DeleteImage deletes a local Docker image via docker_image.del. Unless the
// router is in dry-run mode, it checks container_count first and refuses to
// delete an image still referenced by containers (code 1005, HTTP 409).
func (s *DockerService) DeleteImage(ctx context.Context, req DockerImageDeleteRequest) (map[string]any, error) {
	req.ID = strings.TrimSpace(req.ID)
	req.Namespace = strings.TrimSpace(req.Namespace)
	req.Name = strings.TrimSpace(req.Name)
	req.Tag = strings.TrimSpace(req.Tag)

	param := map[string]any{
		"namespace": req.Namespace,
		"name":      req.Name,
		"tag":       req.Tag,
	}
	if req.ID != "" {
		param["id"] = req.ID
	}

	// Check in-use containers unless caller is in dry-run mode.
	if probeRaw, err := callAction(ctx, s.caller, "docker_image", "show", map[string]any{"TYPE": "data"}); err == nil {
		if !isDryRunPayload(probeRaw) {
			fullRef := req.Name
			if req.Namespace != "" && !strings.Contains(req.Name, "/") {
				fullRef = req.Namespace + "/" + req.Name
			}
			for _, img := range ikuaiapi.ExtractActionList(probeRaw, "data") {
				imgID := ikuaiapi.ActionString(img, "id")
				imgName := ikuaiapi.ActionString(img, "name")
				imgTag := ikuaiapi.ActionString(img, "tag")
				matched := (req.ID != "" && imgID == req.ID) ||
					(req.Name != "" && imgTag == req.Tag && (imgName == req.Name || imgName == fullRef))
				if matched {
					if cnt := ikuaiapi.ActionInt(img, "container_count"); cnt > 0 {
						return nil, ikuaiapi.NewError(
							fmt.Sprintf("image %s:%s is in use by %d container(s)", req.Name, req.Tag, cnt),
							ikuaiapi.WithCode(1005),
							ikuaiapi.WithHTTPStatus(http.StatusConflict),
							ikuaiapi.WithCause(ErrResourceInUse),
						)
					}
					break
				}
			}
		}
	}

	raw, err := callAction(ctx, s.caller, "docker_image", "del", param)
	if err != nil {
		return nil, err
	}
	return ikuaiapi.UnwrapActionResults(raw), nil
}

// ── Networks (docker_network) ────────────────────────────────────────────────

// ListNetworks returns all Docker networks (docker_network.show TYPE=data).
func (s *DockerService) ListNetworks(ctx context.Context) (map[string]any, error) {
	raw, err := callAction(ctx, s.caller, "docker_network", "show", map[string]any{"TYPE": "data"})
	if err != nil {
		return nil, err
	}
	return ikuaiapi.UnwrapActionResults(raw), nil
}

// CreateNetwork creates a Docker network (docker_network.add).
func (s *DockerService) CreateNetwork(ctx context.Context, req DockerNetworkCreateRequest) (map[string]any, error) {
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return nil, ikuaiapi.NewError("network name is required", ikuaiapi.WithCode(4900))
	}
	raw, err := callAction(ctx, s.caller, "docker_network", "add", map[string]any{
		"name":     name,
		"subnet":   strings.TrimSpace(req.Subnet),
		"gateway":  strings.TrimSpace(req.Gateway),
		"subnet6":  strings.TrimSpace(req.Subnet6),
		"gateway6": strings.TrimSpace(req.Gateway6),
		"comment":  strings.TrimSpace(req.Comment),
	})
	if err != nil {
		return nil, err
	}
	return ikuaiapi.UnwrapActionResults(raw), nil
}

// DeleteNetwork deletes a Docker network (docker_network.del), refusing with
// code 1005 (HTTP 409) when containers are still attached.
func (s *DockerService) DeleteNetwork(ctx context.Context, id string) (map[string]any, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, ikuaiapi.NewError("network id is required", ikuaiapi.WithCode(4900))
	}
	if netRaw, err := callAction(ctx, s.caller, "docker_network", "show", map[string]any{"TYPE": "data"}); err == nil {
		if !isDryRunPayload(netRaw) {
			for _, n := range ikuaiapi.ExtractActionList(netRaw, "data") {
				if ikuaiapi.ActionString(n, "id") == id {
					if cs, ok := n["containers"].([]any); ok && len(cs) > 0 {
						return nil, ikuaiapi.NewError(
							"docker network is currently in use by containers",
							ikuaiapi.WithCode(1005),
							ikuaiapi.WithHTTPStatus(http.StatusConflict),
							ikuaiapi.WithCause(ErrResourceInUse),
						)
					}
					break
				}
			}
		}
	}
	raw, err := callAction(ctx, s.caller, "docker_network", "del", map[string]any{"id": id})
	if err != nil {
		return nil, err
	}
	return ikuaiapi.UnwrapActionResults(raw), nil
}

// ── Compose (docker_compose) ─────────────────────────────────────────────────

// ListCompose returns all Docker Compose stacks (docker_compose.show TYPE=data).
func (s *DockerService) ListCompose(ctx context.Context) (map[string]any, error) {
	raw, err := callAction(ctx, s.caller, "docker_compose", "show", map[string]any{"TYPE": "data"})
	if err != nil {
		return nil, err
	}
	return ikuaiapi.UnwrapActionResults(raw), nil
}

// GetComposeDetails returns details for a Compose stack (docker_compose.show TYPE=details).
func (s *DockerService) GetComposeDetails(ctx context.Context, id string) (map[string]any, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, ikuaiapi.NewError("compose id is required", ikuaiapi.WithCode(4900))
	}
	raw, err := callAction(ctx, s.caller, "docker_compose", "show", map[string]any{"TYPE": "details", "id": id})
	if err != nil {
		return nil, err
	}
	return ikuaiapi.UnwrapActionResults(raw), nil
}

// GetComposeDisks returns available disks/directories for a Compose source path
// (docker_compose.show TYPE=disks).
func (s *DockerService) GetComposeDisks(ctx context.Context, srcFile string) (map[string]any, error) {
	srcFile = strings.TrimSpace(srcFile)
	if srcFile == "" {
		srcFile = "/"
	}
	raw, err := callAction(ctx, s.caller, "docker_compose", "show", map[string]any{"TYPE": "disks", "srcfile": srcFile})
	if err != nil {
		return nil, err
	}
	return ikuaiapi.UnwrapActionResults(raw), nil
}

// CreateCompose creates a Docker Compose stack (docker_compose.add).
func (s *DockerService) CreateCompose(ctx context.Context, spec map[string]any) (map[string]any, error) {
	raw, err := callAction(ctx, s.caller, "docker_compose", "add", spec)
	if err != nil {
		return nil, err
	}
	return ikuaiapi.UnwrapActionResults(raw), nil
}

// ComposeAction executes "up", "down", "restart", "clean", "del", or "export"
// on a Compose stack.
func (s *DockerService) ComposeAction(ctx context.Context, id, action string) (map[string]any, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, ikuaiapi.NewError("compose id is required", ikuaiapi.WithCode(4900))
	}
	act := strings.ToLower(strings.TrimSpace(action))
	switch act {
	case "up", "down", "restart", "clean", "del", "export":
		raw, err := callAction(ctx, s.caller, "docker_compose", act, map[string]any{"id": id})
		if err != nil {
			return nil, err
		}
		return ikuaiapi.UnwrapActionResults(raw), nil
	default:
		return nil, ikuaiapi.NewError("unsupported compose action: "+act, ikuaiapi.WithCode(4900))
	}
}

// GetComposeLogs returns logs for a Compose stack (docker_compose.show TYPE=log).
func (s *DockerService) GetComposeLogs(ctx context.Context, id string, sinceMinutes int) (map[string]any, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, ikuaiapi.NewError("compose id is required", ikuaiapi.WithCode(4900))
	}
	if sinceMinutes <= 0 || sinceMinutes > 1440 {
		sinceMinutes = 30
	}
	now := time.Now().Unix()
	raw, err := callAction(ctx, s.caller, "docker_compose", "show", map[string]any{
		"TYPE":      "log",
		"id":        id,
		"starttime": now - int64(sinceMinutes)*60,
		"stoptime":  now,
	})
	if err != nil {
		return nil, err
	}
	return ikuaiapi.UnwrapActionResults(raw), nil
}

func cloneMap(in map[string]any) map[string]any {
	out := make(map[string]any, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}
