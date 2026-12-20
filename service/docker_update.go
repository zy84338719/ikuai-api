package service

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	ikuaiapi "github.com/zy84338719/ikuai-api"
)

// DockerUpdateItem describes the upstream freshness of one Docker container.
type DockerUpdateItem struct {
	ContainerName  string `json:"container_name"`
	Image          string `json:"image"`
	Tag            string `json:"tag"`
	LocalDigest    string `json:"local_digest"`
	UpstreamDigest string `json:"upstream_digest"`
	UpdateStatus   string `json:"update_status"` // up_to_date | update_available | unknown
	SuggestedTag   string `json:"suggested_tag,omitempty"`
}

// DockerUpdateReport summarizes the result of checking all containers against
// upstream OCI manifests and semantic release lines.
type DockerUpdateReport struct {
	CheckedAt      time.Time          `json:"checked_at"`
	Total          int                `json:"total"`
	UpdatableCount int                `json:"updatable_count"`
	Items          []DockerUpdateItem `json:"items"`
}

var (
	semverLineRe   = regexp.MustCompile(`^([^\d]*)(\d+(?:\.\d+)+)(.*)$`)
	dockerManifest = strings.Join([]string{
		"application/vnd.oci.image.index.v1+json",
		"application/vnd.docker.distribution.manifest.list.v2+json",
		"application/vnd.oci.image.manifest.v1+json",
		"application/vnd.docker.distribution.manifest.v2+json",
	}, ", ")
)

// NormalizeDigest strips whitespace, lowercases, and removes any "sha256:"
// prefix from a Docker digest string.
func NormalizeDigest(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	return strings.TrimPrefix(s, "sha256:")
}

// CheckUpdates compares local Docker image config digests and semantic version
// tags against upstream OCI manifests (mirroring idocker's amd64 config-digest
// comparison so arm64 rebuilds do not cause false-positive update alerts).
func (s *DockerService) CheckUpdates(ctx context.Context) (*DockerUpdateReport, error) {
	ctrRaw, err := callAction(ctx, s.caller, "docker_container", "show", map[string]any{"TYPE": "data"})
	if err != nil {
		return nil, err
	}
	imgRaw, _ := callAction(ctx, s.caller, "docker_image", "show", map[string]any{"TYPE": "data"})

	localByRepoTag := map[string]map[string]any{}
	for _, im := range ikuaiapi.ExtractActionList(imgRaw, "data") {
		key := ikuaiapi.ActionString(im, "name") + ":" + ikuaiapi.ActionString(im, "tag")
		localByRepoTag[key] = im
	}

	containers := ikuaiapi.ExtractActionList(ctrRaw, "data")
	items := make([]DockerUpdateItem, 0, len(containers))
	updatable := 0

	for _, ctr := range containers {
		cName := ikuaiapi.ActionString(ctr, "name")
		imgFull := ikuaiapi.ActionString(ctr, "image")
		repo, ns, name, tag := SplitImageRef(imgFull)
		localDigest := NormalizeDigest(ikuaiapi.ActionString(localByRepoTag[repo+":"+tag], "id"))
		if localDigest == "" {
			localDigest = NormalizeDigest(ikuaiapi.ActionString(ctr, "image_id", "id"))
		}

		upDigest, ok := s.FetchUpstreamAmd64ConfigDigest(ctx, repo, tag)
		status := "unknown"
		suggested := ""

		if newest := s.checkSemverLineUpgrade(ctx, ns, name, tag); newest != "" {
			suggested = newest
			status = "update_available"
		} else if ok && localDigest != "" && upDigest != "" {
			if strings.EqualFold(localDigest, upDigest) {
				status = "up_to_date"
			} else {
				status = "update_available"
			}
		} else if ok {
			status = "up_to_date"
		}

		if status == "update_available" {
			updatable++
		}
		items = append(items, DockerUpdateItem{
			ContainerName:  cName,
			Image:          imgFull,
			Tag:            tag,
			LocalDigest:    localDigest,
			UpstreamDigest: upDigest,
			UpdateStatus:   status,
			SuggestedTag:   suggested,
		})
	}

	return &DockerUpdateReport{
		CheckedAt:      time.Now().UTC(),
		Total:          len(items),
		UpdatableCount: updatable,
		Items:          items,
	}, nil
}

func (s *DockerService) client() *http.Client {
	if s.upstreamHTTP != nil {
		return s.upstreamHTTP
	}
	return &http.Client{Timeout: 8 * time.Second}
}

func (s *DockerService) fetchRegistryToken(ctx context.Context, repo string) string {
	u := fmt.Sprintf("https://auth.docker.io/token?service=registry.docker.io&scope=repository:%s:pull", repo)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return ""
	}
	resp, err := s.client().Do(req)
	if err != nil {
		return ""
	}
	defer func() { _ = resp.Body.Close() }()
	var body struct {
		Token string `json:"token"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&body); err != nil {
		return ""
	}
	return body.Token
}

// FetchUpstreamAmd64ConfigDigest drills multi-arch OCI indexes down to the
// linux/amd64 sub-manifest config.digest so arm64 rebuilds do not produce false
// update notifications.
func (s *DockerService) FetchUpstreamAmd64ConfigDigest(ctx context.Context, repo, tag string) (string, bool) {
	if repo == "" || tag == "" {
		return "", false
	}
	token := s.fetchRegistryToken(ctx, repo)

	fetchManifest := func(ref string) (string, []byte, bool) {
		u := fmt.Sprintf("https://registry-1.docker.io/v2/%s/manifests/%s", repo, ref)
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			return "", nil, false
		}
		req.Header.Set("Accept", dockerManifest)
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		resp, err := s.client().Do(req)
		if err != nil {
			return "", nil, false
		}
		defer func() { _ = resp.Body.Close() }()
		if resp.StatusCode != http.StatusOK {
			return "", nil, false
		}
		b, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
		if err != nil {
			return "", nil, false
		}
		return resp.Header.Get("Content-Type"), b, true
	}

	ct, raw, ok := fetchManifest(tag)
	if !ok {
		return "", false
	}
	var parsed struct {
		Config struct {
			Digest string `json:"digest"`
		} `json:"config"`
		Manifests []struct {
			Digest   string `json:"digest"`
			Platform struct {
				Architecture string `json:"architecture"`
				OS           string `json:"os"`
			} `json:"platform"`
		} `json:"manifests"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return "", false
	}
	if len(parsed.Manifests) > 0 || strings.Contains(ct, "index") || strings.Contains(ct, "manifest.list") {
		for _, sub := range parsed.Manifests {
			if sub.Platform.OS == "linux" && sub.Platform.Architecture == "amd64" && sub.Digest != "" {
				_, subRaw, subOK := fetchManifest(sub.Digest)
				if subOK {
					var subParsed struct {
						Config struct {
							Digest string `json:"digest"`
						} `json:"config"`
					}
					if json.Unmarshal(subRaw, &subParsed) == nil && subParsed.Config.Digest != "" {
						return NormalizeDigest(subParsed.Config.Digest), true
					}
				}
			}
		}
		return "", false
	}
	if parsed.Config.Digest != "" {
		return NormalizeDigest(parsed.Config.Digest), true
	}
	return "", false
}

// ProbeUpstreamTagExists performs idocker's 3-state tag preflight against
// Docker Hub: returns (exists=false, checked=true) ONLY on explicit HTTP 404;
// transport/auth errors fail open with (true, false) so private mirrors work.
func (s *DockerService) ProbeUpstreamTagExists(ctx context.Context, repo, tag string) (exists bool, checked bool) {
	if repo == "" || tag == "" {
		return true, false
	}
	token := s.fetchRegistryToken(ctx, repo)
	u := fmt.Sprintf("https://registry-1.docker.io/v2/%s/manifests/%s", repo, tag)
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, u, nil)
	if err != nil {
		return true, false
	}
	req.Header.Set("Accept", "application/vnd.docker.distribution.manifest.v2+json, application/vnd.oci.image.index.v1+json, application/vnd.oci.image.manifest.v1+json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := s.client().Do(req)
	if err != nil {
		return true, false
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == http.StatusNotFound {
		return false, true
	}
	if resp.StatusCode == http.StatusOK {
		return true, true
	}
	return true, false
}

func (s *DockerService) checkSemverLineUpgrade(ctx context.Context, namespace, name, currentTag string) string {
	curPrefix, curNums, curSuffix, curOK := ParseSemverTag(currentTag)
	if !curOK {
		return ""
	}
	u := fmt.Sprintf("https://hub.docker.com/v2/repositories/%s/%s/tags?page_size=100", namespace, name)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return ""
	}
	resp, err := s.client().Do(req)
	if err != nil {
		return ""
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return ""
	}
	var body struct {
		Results []struct {
			Name string `json:"name"`
		} `json:"results"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&body); err != nil {
		return ""
	}
	bestTag := currentTag
	bestNums := curNums
	for _, r := range body.Results {
		pre, nums, suf, ok := ParseSemverTag(r.Name)
		if !ok || pre != curPrefix || suf != curSuffix {
			continue
		}
		if CompareNumericSemver(nums, bestNums) > 0 {
			bestNums = nums
			bestTag = r.Name
		}
	}
	if bestTag != currentTag {
		return bestTag
	}
	return ""
}

// ParseSemverTag parses a semantic version tag into (prefix, numeric segments,
// suffix, ok), ignoring floating variant tags like "latest" or "alpine".
func ParseSemverTag(tag string) (prefix string, nums []int, suffix string, ok bool) {
	lower := strings.ToLower(strings.TrimSpace(tag))
	switch lower {
	case "latest", "stable", "main", "master", "dev", "slim", "ssh", "alpine", "edge":
		return "", nil, "", false
	}
	m := semverLineRe.FindStringSubmatch(tag)
	if len(m) != 4 {
		return "", nil, "", false
	}
	parts := strings.Split(m[2], ".")
	nums = make([]int, len(parts))
	for i, p := range parts {
		v, err := strconv.Atoi(p)
		if err != nil {
			return "", nil, "", false
		}
		nums[i] = v
	}
	return m[1], nums, m[3], true
}

// CompareNumericSemver compares two numeric version slices (-1, 0, +1).
func CompareNumericSemver(a, b []int) int {
	n := len(a)
	if len(b) > n {
		n = len(b)
	}
	for i := 0; i < n; i++ {
		av, bv := 0, 0
		if i < len(a) {
			av = a[i]
		}
		if i < len(b) {
			bv = b[i]
		}
		if av > bv {
			return 1
		}
		if av < bv {
			return -1
		}
	}
	return 0
}
