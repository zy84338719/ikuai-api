// Package-level client wiring for iKuai 4.0's root /Action/call protocol:
// POST /Action/login (sess_key cookie session), POST /Action/call dispatch,
// automatic single-retry re-login on code=1008, and envelope helpers.
//
// iKuai OS 4.0 hosts Docker (docker, docker_server, docker_container,
// docker_image, docker_network, docker_compose) and QEMU/KVM Virtual Machines
// (qemu) on POST /Action/call using the web admin session cookie, rather than
// /api/v4.0/* Bearer tokens.
package ikuaiapi

import (
	"bytes"
	"context"
	"crypto/md5" //nolint:gosec // iKuai 4.0 /Action/login wire protocol mandates MD5 hex lowercase
	"crypto/tls"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/oekit/logx"
	"github.com/oekit/pkg/contextx"
	oekerrors "github.com/oekit/pkg/errors"
	"github.com/oekit/pkg/httpjson"
)

// actionLoginSalt is the fixed client salt expected by iKuai 4.0 /Action/login
// when building the legacy-compatible "pass" field alongside "passwd" (MD5 hex).
const actionLoginSalt = "salt_11"

// ActionClientOption configures an ActionClient at construction time.
type ActionClientOption func(*ActionClient)

// WithActionCredentials sets the iKuai web admin username and password used for
// POST /Action/login session cookie authentication.
func WithActionCredentials(username, password string) ActionClientOption {
	return func(a *ActionClient) {
		a.username = strings.TrimSpace(username)
		a.password = password
	}
}

// WithActionTokenFallback sets an optional Bearer token attached to /Action/call
// requests. Some firmware builds accept Bearer auth without a cookie jar, so
// passing a token allows ActionClient to work without web credentials too.
func WithActionTokenFallback(token string) ActionClientOption {
	return func(a *ActionClient) {
		a.Token = strings.TrimSpace(token)
	}
}

// WithActionTimeout sets the per-request timeout (default 30s).
func WithActionTimeout(d time.Duration) ActionClientOption {
	return func(a *ActionClient) {
		if d > 0 {
			a.timeout = d
		}
	}
}

// WithActionInsecureSkipVerify controls TLS certificate verification for
// self-signed router certificates.
func WithActionInsecureSkipVerify(skip bool) ActionClientOption {
	return func(a *ActionClient) {
		if !skip {
			return
		}
		if a.HTTPClient == nil {
			a.HTTPClient = &http.Client{Timeout: defaultTimeout}
		}
		if tr, ok := a.HTTPClient.Transport.(*http.Transport); ok {
			if tr.TLSClientConfig == nil {
				tr.TLSClientConfig = &tls.Config{}
			}
			tr.TLSClientConfig.InsecureSkipVerify = true //nolint:gosec
		} else if a.HTTPClient.Transport == nil {
			a.HTTPClient.Transport = &http.Transport{
				TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, //nolint:gosec
			}
		}
	}
}

// WithActionHTTPClient replaces the underlying *http.Client. A nil client
// fails fast at construction with ErrNilHTTPClient.
func WithActionHTTPClient(h *http.Client) ActionClientOption {
	return func(a *ActionClient) { a.HTTPClient = h }
}

// WithActionRawMode controls whether Call returns the full JSON envelope
// (true) or the unwrapped results/data payload (false, default).
func WithActionRawMode(raw bool) ActionClientOption {
	return func(a *ActionClient) { a.RawMode = raw }
}

// WithActionDryRun turns every call into a local request preview without
// contacting the router.
func WithActionDryRun(dry bool) ActionClientOption {
	return func(a *ActionClient) { a.DryRun = dry }
}

// WithActionMetrics attaches a Metrics collector shared with request stats.
func WithActionMetrics(m *Metrics) ActionClientOption {
	return func(a *ActionClient) { a.metrics = m }
}

// WithActionLogger attaches a per-client structured logger.
func WithActionLogger(l logx.Logger) ActionClientOption {
	return func(a *ActionClient) { a.slogger = l }
}

// ActionClient is the cookie-session /Action/call client for iKuai 4.0 routers.
//
// It lazily logs in via POST /Action/login using the configured web credentials,
// persists the sess_key cookie in an in-memory jar, and automatically re-logs in
// once when /Action/call replies with iKuai code 1008 (session expired).
type ActionClient struct {
	BaseURL    string
	Token      string
	HTTPClient *http.Client
	UserAgent  string
	RawMode    bool
	DryRun     bool

	username   string
	password   string
	timeout    time.Duration
	metrics    *Metrics
	slogger    logx.Logger
	loginMu    sync.Mutex
	loggedIn   bool
	closeOnce  closeOnce
}

// NewActionClient constructs an ActionClient targeting baseURL (e.g.
// "https://192.168.1.1").
func NewActionClient(baseURL string, opts ...ActionClientOption) (*ActionClient, error) {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if baseURL == "" {
		return nil, ErrNotConfigured
	}
	if _, err := url.Parse(baseURL); err != nil {
		return nil, oekerrors.Wrap(err, "ikuaiapi: parse action baseURL")
	}

	jar, _ := cookiejar.New(nil)
	a := &ActionClient{
		BaseURL: baseURL,
		HTTPClient: &http.Client{
			Timeout: defaultTimeout,
			Jar:     jar,
			Transport: &http.Transport{
				TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, //nolint:gosec
			},
		},
		UserAgent: "ikuai-api-go/4",
		timeout:   defaultTimeout,
	}
	for _, opt := range opts {
		opt(a)
	}
	if a.HTTPClient == nil {
		return nil, ErrNilHTTPClient
	}
	if a.HTTPClient.Jar == nil {
		clone := *a.HTTPClient
		j, _ := cookiejar.New(nil)
		clone.Jar = j
		a.HTTPClient = &clone
	}
	a.HTTPClient.Transport = retryAfterTransport{
		RetryAfterTransport: httpjson.RetryAfterTransport{Base: a.HTTPClient.Transport},
	}
	return a, nil
}

// WithWebSession creates an ActionClient sharing c's BaseURL, timeout, dry-run
// flag, metrics and logger, authenticating against /Action/login with username
// and password.
func (c *Client) WithWebSession(username, password string) *ActionClient {
	baseURL := ""
	timeout := defaultTimeout
	dry := false
	metrics := (*Metrics)(nil)
	slogger := logx.Logger(nil)
	ua := "ikuai-api-go/4"
	token := ""
	if c != nil {
		baseURL = c.BaseURL
		if c.timeout > 0 {
			timeout = c.timeout
		}
		dry = c.DryRun
		metrics = c.metrics
		slogger = c.slogger
		if c.UserAgent != "" {
			ua = c.UserAgent
		}
		token = c.Token
	}
	jar, _ := cookiejar.New(nil)
	var transport http.RoundTripper
	if c != nil && c.HTTPClient != nil {
		transport = c.HTTPClient.Transport
	}
	a := &ActionClient{
		BaseURL:    strings.TrimRight(strings.TrimSpace(baseURL), "/"),
		Token:      token,
		HTTPClient: &http.Client{Timeout: timeout, Jar: jar, Transport: transport},
		UserAgent:  ua,
		DryRun:     dry,
		username:   strings.TrimSpace(username),
		password:   password,
		timeout:    timeout,
		metrics:    metrics,
		slogger:    slogger,
	}
	if a.HTTPClient.Transport == nil {
		a.HTTPClient.Transport = retryAfterTransport{
			RetryAfterTransport: httpjson.RetryAfterTransport{
				Base: &http.Transport{
					TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, //nolint:gosec
				},
			},
		}
	}
	return a
}

// ActionClient returns the ActionClient wired onto c. If WithWebCredentials was
// supplied at construction, it is already configured with those web credentials.
func (c *Client) ActionClient() *ActionClient {
	if c == nil {
		return nil
	}
	c.actionOnce.Do(func() {
		if c.action == nil {
			c.action = c.WithWebSession("", "")
		}
	})
	return c.action
}

// HasWebCredentials reports whether non-empty web admin username and password
// are configured for POST /Action/login.
func (a *ActionClient) HasWebCredentials() bool {
	return a != nil && strings.TrimSpace(a.username) != "" && a.password != ""
}

// BaseHost returns the router hostname or IP extracted from BaseURL.
func (a *ActionClient) BaseHost() string {
	if a == nil {
		return ""
	}
	u, err := url.Parse(strings.TrimSpace(a.BaseURL))
	if err != nil {
		return ""
	}
	return u.Hostname()
}

// Login explicitly authenticates against POST /Action/login and stores the
// sess_key cookie in the client's jar. Calling Login(nil) is safe (normalized
// to context.Background()).
func (a *ActionClient) Login(ctx context.Context) error {
	if a == nil {
		return ErrNotConfigured
	}
	ctx = contextx.OrBackground(ctx)
	if a.DryRun {
		return nil
	}
	a.loginMu.Lock()
	defer a.loginMu.Unlock()
	return a.loginLocked(ctx)
}

func md5HexLower(s string) string {
	sum := md5.Sum([]byte(s)) //nolint:gosec // required by iKuai 4.0 /Action/login wire format
	return hex.EncodeToString(sum[:])
}

func (a *ActionClient) loginLocked(ctx context.Context) error {
	if !a.HasWebCredentials() {
		return NewError(
			"router web username/password not configured for /Action/login",
			WithCode(errCodeValidation),
			WithCause(ErrActionCredentialsRequired),
		)
	}
	reqCtx := ctx
	if a.timeout > 0 {
		var cancel context.CancelFunc
		reqCtx, cancel = context.WithTimeout(ctx, a.timeout)
		defer cancel()
	}
	reqCtx = httpjson.WithRetryAfterSink(reqCtx)

	payload := map[string]any{
		"username":          a.username,
		"passwd":            md5HexLower(a.password),
		"pass":              base64.StdEncoding.EncodeToString([]byte(actionLoginSalt + a.password)),
		"remember_password": "",
	}
	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return NewError("encode /Action/login payload: "+err.Error(), WithCause(err))
	}

	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, a.BaseURL+"/Action/login", bytes.NewReader(bodyBytes))
	if err != nil {
		return NewError("build /Action/login request: "+err.Error(), WithCause(err))
	}
	req.Header.Set("Content-Type", "application/json;charset=utf-8")
	req.Header.Set("Accept", "application/json")
	if a.UserAgent != "" {
		req.Header.Set("User-Agent", a.UserAgent)
	}

	start := time.Now()
	resp, err := a.HTTPClient.Do(req)
	if err != nil {
		a.recordMetrics(time.Since(start), true)
		return &NetworkError{Message: "/Action/login transport error: " + redactActionError(err.Error()), Cause: err}
	}
	defer func() { _ = resp.Body.Close() }()

	raw, err := readCappedBody(resp.Body)
	retryAfter := httpjson.RetryAfterFrom(reqCtx)
	if err != nil {
		a.recordMetrics(time.Since(start), true)
		return err
	}
	a.recordMetrics(time.Since(start), resp.StatusCode != http.StatusOK)

	if resp.StatusCode != http.StatusOK {
		return NewError(
			"/Action/login HTTP "+fmt.Sprint(resp.StatusCode)+": "+redactActionError(summarizeBody(raw)),
			WithHTTPStatus(resp.StatusCode),
			WithRetryAfter(retryAfter),
		)
	}

	var lr struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		ErrMsg  string `json:"ErrMsg"`
	}
	if err := json.Unmarshal(raw, &lr); err != nil {
		return NewError("invalid /Action/login JSON response", WithHTTPStatus(resp.StatusCode), WithCause(err))
	}
	if lr.Code != 0 {
		msg := strings.TrimSpace(lr.Message)
		if msg == "" {
			msg = strings.TrimSpace(lr.ErrMsg)
		}
		if msg == "" {
			msg = "login rejected"
		}
		return NewError(
			"/Action/login failed: "+redactActionError(msg),
			WithCode(lr.Code),
			WithHTTPStatus(resp.StatusCode),
		)
	}
	a.loggedIn = true
	return nil
}

// CallAction invokes POST /Action/call with {"func_name", "action", "param"},
// authenticating lazily via POST /Action/login when web credentials are set and
// automatically re-logging in once on code=1008 (session expired).
//
// CallAction validates the iKuai JSON envelope (code == 0 or 20000) and returns
// the full JSON envelope so callers and service helpers can inspect both
// code/message and results/data uniformly. It satisfies service.ActionCaller.
func (a *ActionClient) CallAction(ctx context.Context, funcName, action string, param any) (json.RawMessage, error) {
	if a == nil {
		return nil, ErrNotConfigured
	}
	ctx = contextx.OrBackground(ctx)
	funcName = strings.TrimSpace(funcName)
	action = strings.TrimSpace(action)
	if funcName == "" {
		return nil, NewError("func_name is required", WithCode(errCodeValidation))
	}
	if action == "" {
		return nil, NewError("action is required", WithCode(errCodeValidation))
	}
	if param == nil {
		param = map[string]any{}
	}

	if a.DryRun {
		return dryRunActionPreview(funcName, action, param), nil
	}

	hasCreds := a.HasWebCredentials()
	for attempt := 0; attempt < 2; attempt++ {
		if hasCreds {
			a.loginMu.Lock()
			if !a.loggedIn {
				if err := a.loginLocked(ctx); err != nil {
					a.loginMu.Unlock()
					return nil, err
				}
			}
			a.loginMu.Unlock()
		}

		raw, err := a.doActionOnce(ctx, funcName, action, param)
		if err != nil {
			if apiErr, ok := isAPIError(err); ok && apiErr.IsAuthFailure() && hasCreds && attempt == 0 {
				a.loginMu.Lock()
				a.loggedIn = false
				reErr := a.loginLocked(ctx)
				a.loginMu.Unlock()
				if reErr != nil {
					return nil, reErr
				}
				continue
			}
			return nil, err
		}
		return raw, nil
	}
	return nil, NewError("/Action/call failed after session refresh", WithCode(1008), WithHTTPStatus(http.StatusUnauthorized))
}

// Call invokes POST /Action/call and, when RawMode is false, unwraps the inner
// results/data object via UnwrapActionRaw. When RawMode is true, it returns the
// full envelope unchanged.
func (a *ActionClient) Call(ctx context.Context, funcName, action string, param any) (json.RawMessage, error) {
	raw, err := a.CallAction(ctx, funcName, action, param)
	if err != nil {
		return nil, err
	}
	if a.DryRun || a.RawMode {
		return raw, nil
	}
	return UnwrapActionRaw(raw), nil
}

func (a *ActionClient) doActionOnce(ctx context.Context, funcName, action string, param any) (json.RawMessage, error) {
	reqBody, err := json.Marshal(map[string]any{
		"func_name": funcName,
		"action":    action,
		"param":     param,
	})
	if err != nil {
		return nil, NewError("encode /Action/call body: "+err.Error(), WithCause(err))
	}

	reqCtx := ctx
	if a.timeout > 0 {
		var cancel context.CancelFunc
		reqCtx, cancel = context.WithTimeout(ctx, a.timeout)
		defer cancel()
	}
	reqCtx = httpjson.WithRetryAfterSink(reqCtx)

	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, a.BaseURL+"/Action/call", bytes.NewReader(reqBody))
	if err != nil {
		return nil, NewError("build /Action/call request: "+err.Error(), WithCause(err))
	}
	req.Header.Set("Content-Type", "application/json;charset=utf-8")
	req.Header.Set("Accept", "application/json")
	if a.UserAgent != "" {
		req.Header.Set("User-Agent", a.UserAgent)
	}
	if a.Token != "" {
		req.Header.Set("Authorization", "Bearer "+a.Token)
	}

	a.logCtx(reqCtx, LogLevelDebug, "sending action call", "func_name", funcName, "action", action)
	start := time.Now()
	resp, err := a.HTTPClient.Do(req)
	if err != nil {
		a.recordMetrics(time.Since(start), true)
		return nil, &NetworkError{Message: "/Action/call request failed: " + redactActionError(err.Error()), Cause: err}
	}
	defer func() { _ = resp.Body.Close() }()

	raw, err := readCappedBody(resp.Body)
	retryAfter := httpjson.RetryAfterFrom(reqCtx)
	if err != nil {
		a.recordMetrics(time.Since(start), true)
		return nil, err
	}
	a.recordMetrics(time.Since(start), resp.StatusCode >= 400)

	body := SanitizeNil(raw)
	if resp.StatusCode >= 400 {
		return nil, actionHTTPStatusError(resp.StatusCode, body, retryAfter)
	}
	if len(bytes.TrimSpace(body)) == 0 {
		return json.RawMessage(`{"code":0,"message":"Success"}`), nil
	}
	if err := ParseActionEnvelope(body); err != nil {
		return nil, err
	}
	return json.RawMessage(body), nil
}

func (a *ActionClient) recordMetrics(dur time.Duration, hasError bool) {
	if a.metrics != nil {
		a.metrics.RecordRequest(dur, hasError)
	}
}

func (a *ActionClient) logCtx(ctx context.Context, level LogLevel, msg string, kv ...any) {
	if !enabled(level) {
		return
	}
	l := a.slogger
	if l == nil {
		l = log()
	}
	switch level {
	case LogLevelDebug:
		l.CtxDebug(ctx, msg, kv...)
	case LogLevelInfo:
		l.CtxInfo(ctx, msg, kv...)
	case LogLevelWarn:
		l.CtxWarn(ctx, msg, kv...)
	default:
		l.CtxError(ctx, msg, kv...)
	}
}

// Close releases idle connections on the underlying transport. Safe to call
// multiple times or with a nil ctx.
func (a *ActionClient) Close(ctx context.Context) error {
	if a == nil {
		return nil
	}
	ctx = contextx.OrBackground(ctx)
	a.closeOnce.once.Do(func() {
		if a.HTTPClient == nil {
			return
		}
		transport, ok := a.HTTPClient.Transport.(interface{ CloseIdleConnections() })
		if !ok {
			return
		}
		transport.CloseIdleConnections()
		if err := ctx.Err(); err != nil {
			a.closeOnce.err = oekerrors.Wrap(err, "ikuai-api: close action client")
		}
	})
	return a.closeOnce.err
}

func readCappedBody(r io.Reader) ([]byte, error) {
	raw, err := io.ReadAll(io.LimitReader(r, maxResponseBody+1))
	if err != nil {
		return nil, NewError("read response body: "+err.Error(), WithCause(err))
	}
	if len(raw) > maxResponseBody {
		return nil, NewError(fmt.Sprintf("response body exceeds %d bytes", maxResponseBody))
	}
	return raw, nil
}

func actionHTTPStatusError(status int, body []byte, retryAfter time.Duration) error {
	msg := summarizeBody(body)
	var env actionErrorEnvelope
	_ = json.Unmarshal(body, &env)
	if env.Message != "" {
		msg = env.Message
	} else if env.ErrMsg != "" {
		msg = env.ErrMsg
	}
	details := env.parseDetails()
	return NewError(
		redactActionError(msg),
		WithHTTPStatus(status),
		WithCode(env.Code),
		WithDetails(details),
		WithRetryAfter(retryAfter),
	)
}

type actionErrorEnvelope struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	ErrMsg  string          `json:"ErrMsg"`
	Details []APIErrorDetail `json:"details"`
	Errors  json.RawMessage `json:"errors"`
}

func (e actionErrorEnvelope) parseDetails() []APIErrorDetail {
	out := make([]APIErrorDetail, 0, len(e.Details)+1)
	out = append(out, e.Details...)
	trimmed := bytes.TrimSpace(e.Errors)
	if len(trimmed) > 0 && string(trimmed) != "null" && string(trimmed) != `""` {
		var parsed []APIErrorDetail
		if json.Unmarshal(trimmed, &parsed) == nil && len(parsed) > 0 {
			out = append(out, parsed...)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// ParseActionEnvelope inspects an /Action/call or /Action/login JSON envelope.
// It returns a typed *APIError (carrying an oekit BizError) when code != 0 and
// code != 20000, or nil on success / empty body.
func ParseActionEnvelope(raw json.RawMessage) error {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return nil
	}
	var env actionErrorEnvelope
	if err := json.Unmarshal(trimmed, &env); err != nil {
		return NewError("decode /Action/call envelope: "+err.Error(), WithHTTPStatus(200), WithCause(err))
	}
	if envelopeCodeOK(env.Code) {
		return nil
	}
	msg := strings.TrimSpace(env.Message)
	if msg == "" {
		msg = strings.TrimSpace(env.ErrMsg)
	}
	errDetail := strings.TrimSpace(string(env.Errors))
	if errDetail != "" && errDetail != "null" && errDetail != `""` {
		if msg == "" {
			msg = errDetail
		} else {
			msg = msg + ": " + errDetail
		}
	}
	if msg == "" {
		msg = "action call failed"
	}
	return NewError(
		redactActionError(msg),
		WithHTTPStatus(http.StatusOK),
		WithCode(env.Code),
		WithDetails(env.parseDetails()),
	)
}

// UnwrapActionRaw extracts the inner "results" or "data" raw JSON value from an
// /Action/call envelope, falling back to the original payload when neither key
// is present.
func UnwrapActionRaw(raw json.RawMessage) json.RawMessage {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return trimmed
	}
	var env struct {
		Results json.RawMessage `json:"results"`
		Data    json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(trimmed, &env); err != nil {
		return raw
	}
	if len(env.Results) > 0 && string(env.Results) != "null" {
		return env.Results
	}
	if len(env.Data) > 0 && string(env.Data) != "null" {
		return env.Data
	}
	return raw
}

// UnwrapActionResults decodes an /Action/call response into its inner map
// ("results" preferred, then "data", else the top-level object).
func UnwrapActionResults(raw json.RawMessage) map[string]any {
	var obj map[string]any
	if err := json.Unmarshal(raw, &obj); err != nil || obj == nil {
		return map[string]any{}
	}
	if res, ok := obj["results"].(map[string]any); ok {
		return res
	}
	if data, ok := obj["data"].(map[string]any); ok {
		return data
	}
	return obj
}

// ExtractActionList safely extracts a JSON array of objects from an /Action/call
// or v4 REST response, descending through envelope keys ("results", "data") and
// named collection keys (e.g. "data", "image", "snapshot"). Empty objects {}
// returned by iKuai firmware for empty arrays yield a non-nil empty slice.
func ExtractActionList(raw json.RawMessage, keys ...string) []map[string]any {
	if len(bytes.TrimSpace(raw)) == 0 {
		return []map[string]any{}
	}
	var direct []map[string]any
	if err := json.Unmarshal(raw, &direct); err == nil {
		if direct == nil {
			return []map[string]any{}
		}
		return direct
	}
	obj := UnwrapActionResults(raw)
	for _, k := range keys {
		if arr, ok := obj[k].([]any); ok {
			out := make([]map[string]any, 0, len(arr))
			for _, item := range arr {
				if mp, ok := item.(map[string]any); ok {
					out = append(out, mp)
				}
			}
			return out
		}
	}
	return []map[string]any{}
}

// ActionString returns the first non-empty string representation among keys in m.
func ActionString(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := m[k]; ok && v != nil {
			if s, ok := v.(string); ok && s != "" {
				return s
			}
		}
	}
	return ""
}

// ActionInt returns the first integer representation among keys in m.
func ActionInt(m map[string]any, keys ...string) int {
	for _, k := range keys {
		if v, ok := m[k]; ok && v != nil {
			switch n := v.(type) {
			case int:
				return n
			case int64:
				return int(n)
			case float64:
				return int(n)
			case json.Number:
				if parsed, err := n.Int64(); err == nil {
					return int(parsed)
				}
			case string:
				trimmed := strings.TrimSpace(n)
				if trimmed != "" {
					var parsed int
					if _, err := fmt.Sscanf(trimmed, "%d", &parsed); err == nil {
						return parsed
					}
				}
			}
		}
	}
	return 0
}

// ActionBool reports whether the first matching key in m is truthy
// (bool true, non-zero number, or "yes"/"true"/"1").
func ActionBool(m map[string]any, keys ...string) (bool, bool) {
	for _, k := range keys {
		v, ok := m[k]
		if !ok || v == nil {
			continue
		}
		switch x := v.(type) {
		case bool:
			return x, true
		case int:
			return x != 0, true
		case float64:
			return x != 0, true
		case string:
			s := strings.ToLower(strings.TrimSpace(x))
			if s == "yes" || s == "true" || s == "1" {
				return true, true
			}
			if s == "no" || s == "false" || s == "0" {
				return false, true
			}
		}
	}
	return false, false
}

// redactActionError ensures credentials passed to ActionClient are never echoed
// back in transport or router error messages.
func redactActionError(msg string) string {
	lower := strings.ToLower(msg)
	for _, sensitive := range []string{"passwd", "password", "cookie", "sess_key"} {
		if strings.Contains(lower, sensitive) {
			return "[redacted sensitive error]"
		}
	}
	return msg
}
