# Changelog

## Unreleased

## v1.7.0 — 2026-12-20

Adds `service.NetworkOpsService` covering ARP binding & anti-snoop, multi-line
DNS overrides, DHCP server pools, app-protocol flow breakdown, Web admin
accounts, and cloud service binding status over `/Action/call`.

### Added

- **Typed `service.NetworkOpsService`** (`service/network_ops.go`, `service/network_ops_test.go`):
  - `ListARP` / `ARPAction` (`arp` bind/unbind/del)
  - `ListMultiLineDNS` / `MultiLineDNSAction` (`dns_replace` per-WAN DNS rules)
  - `ListDHCPServers` / `DHCPServerAction` (`dhcp_server` pool toggle/del)
  - `GetAppFlowSummary` (`monitor_app_flow` L1/L2/L3 protocol traffic breakdown)
  - `ListWebAdminUsers` / `DeleteWebAdminUser` (`webuser`)
  - `GetCloudServiceBinding` (`register`)
  - Accessors: `APIClient.NetOps()`, `ActionAPI.NetOps()`, `NewNetworkOpsService(caller)`.

## v1.6.0 — 2026-12-20

Extends the root `/Action/call` typed service layer to cover the remaining
iKuai 4.0 management pages beyond `ikuai-cli`, organized cleanly into three
cohesive services sharing the `ActionCaller` contract.

### Added

- **Typed `service.AdminService`** (`service/admin.go`):
  - **API Tokens** (`api_tokens`, `/loginManagementApiToken` & `/apiTokenAdd`):
    `ListAPITokens`, `GetAPITokenStatus`, `CreateAPIToken`, `DeleteAPIToken`.
  - **Custom Protocols** (`dprotos`, `dprotos_l7`): `ListCustomProtocols`,
    `CustomProtocolAction`, `ListAdvancedCustomProtocols`, `AdvancedCustomProtocolAction`.
  - **Notification Push** (`notice_temp`/`notice_cycle`/`notice_remind`/`notice_expires`):
    `ListNoticeTemplates`, `ListNoticeRules`, `NoticeRuleAction`.
  - **System Admin**: `ListDDNS`/`DDNSAction`, `ListRebootPlans`/`RebootPlanAction`,
    `ListWOL`/`WOLAction`, `GetAutoBackup`, `GetSSLCertificate`,
    `GetCloudFirewallStatus`, `GetWatchdog`.

- **Typed `service.StorageService`** (`service/storage.go`):
  - **File Management** (`file_mgmt`): `ListFiles`, `CreateDir`, `RemoveFile`,
    `RenameFile`, `FileDownloadPath`.
  - **RAID Management** (`raid_mgmt`): `ListRAID`, `UpdateRAID`, `DeleteRAID`.
  - **App Market** (`appmarket`): `AppMarketStatus`, `ListAppMarket`, `AppMarketAction`.
  - **Double Hot Standby / VRRP** (`vrrp_config`): `GetVRRP`, `SaveVRRP`,
    `VRRPWebSync`, `VRRPPower`.

- **Typed `service.ToolsService`** (`service/tools.go`):
  - **Packet Capture** (`tcpdump`): `ListCaptures`, `ListCaptureInterfaces`,
    `GetCaptureDetail`, `CaptureAction`.
  - **Multicast / IPTV / UDPXY** (`igmp_proxy`, `iptv`, `udp_proxy`):
    `GetMulticastConfig`, `SaveIGMPProxy`, `SaveIPTV`, `UDPXYAction`.
  - **Network Diagnostics**: `ListDiagnosticInterfaces`, `StartPing`/`StopPing`/`GetPingStatus`,
    `StartTraceroute`/`StopTraceroute`/`GetTracerouteStatus`,
    `GetSpeedtestInfo`/`StartSpeedtest`/`StopSpeedtest`,
    `GetIperfInfo`/`SaveIperfServer`/`StartIperf`/`StopIperf`.

- **Accessors & tests**: `APIClient.Admin()`/`ActionAPI.Admin()`, `APIClient.Storage()`/`ActionAPI.Storage()`,
  `APIClient.Tools()`/`ActionAPI.Tools()`, and unit test suite (`service/extra_test.go`).

## v1.5.0 — 2026-12-20

Adds typed iKuai 4.0 **Disk & Partition Management** (`service.DiskService`)
backed by root `/Action/call` (`func_name="disk_mgmt"`), with full partition
validation, system-partition protection, and capacity summary aggregation.

### Added

- **Typed `service.DiskService`** (`service/disk.go`, `service/disk_test.go`):
  - `List(ctx)` (`disk_mgmt.show TYPE=data`): parses physical disks (model trim,
    SSD/HDD, removable, system, RAID, creating), filters extended container rows
    (`type==1`), flags built-in system partitions (`part3` system config,
    `part5` system log), and computes capacity & busy summary KPIs.
  - `Partition(ctx, req)` (`disk_mgmt.partition_disk`): enforces iKuai 4.0
    partition count limits (4 on system disk, 8 on non-system disk), converts
    `SizesGB`/`PartsMB`, forces trailing `partN=0` for remaining space, and
    flags `RequiresRestart` on system disks.
  - `Format(ctx, part)` (`disk_mgmt.partition_format`): formats a partition and
    reports `RequiresRestart` when formatting a system built-in partition.
  - `Bind(ctx, req)` (`disk_mgmt.partition_set`): validates `mt_purpose` (`0..5`)
    and `mt_name` rules (required for purpose `1`, max 16 UTF-8 bytes, valid
    character set, cleared for other purposes) and blocks rebinding system
    `part3`/`part5`.
  - Helpers & accessors: `APIClient.Disk()`, `ActionAPI.Disk()`,
    `NewDiskService(caller)`, `DiskPurposeLabel`, `IsSystemProtectedPartition`,
    and `FormatByteSize`.

## v1.4.0 — 2026-12-20

Adds native support for iKuai 4.0's root `/Action/call` modules — **Docker** and
**QEMU/KVM Virtual Machines** — along with a reusable cookie-session
`ActionClient`, typed `service.DockerService` / `service.VMService` packages,
and `APIError` classification helpers. Zero third-party dependencies added;
all existing `v1.3.x` callers remain source-compatible.

### Added

- **Root `/Action/login` + `/Action/call` `ActionClient`** (`action.go`):
  - Thread-safe cookie-session client with lazy `POST /Action/login` (`sess_key`
    cookie jar) and automatic single re-login/retry on `code=1008` or HTTP
    401/403.
  - Optional Bearer token fallback (`WithActionTokenFallback`) and
    `ClientOption` integration (`WithWebCredentials`, `Client.WithWebSession`,
    `Client.ActionClient`) so one `service.APIClient` exposes `api.Docker()` and
    `api.VM()` alongside the 157 `/api/v4.0/*` REST services.
  - Built-in 64 MiB response cap, `SanitizeNil`, secret error redaction,
    `DryRun`, `RawMode`, `Metrics`, `Close(ctx)` (`sync.Once`, nil-ctx safe),
    and unified envelope helpers (`ParseActionEnvelope`, `UnwrapActionRaw`,
    `UnwrapActionResults`, `ExtractActionList`, `ActionString`/`ActionInt`/`ActionBool`).

- **Typed `service.DockerService`** (`service/docker.go`, `service/docker_update.go`):
  - Full coverage across `docker`, `docker_server`, `docker_container`,
    `docker_image`, `docker_network`, and `docker_compose` (status, install,
    overview, server config/mirrors/disks/power, container CRUD/inspect/stats/logs/restart,
    image search/tags/pull/in-use delete, network CRUD/in-use delete, Compose
    CRUD/disks/logs).
  - Built-in iKuai string encoder (`EncodeDockerString`, no double-encoding),
    `SplitImageRef`, 3-state upstream tag preflight (`ProbeUpstreamTagExists`),
    and OCI `linux/amd64` config-digest + semver line update checking (`CheckUpdates`).

- **Typed `service.VMService`** (`service/vm.go`):
  - Full coverage across QEMU/KVM virtual machines (`qemu`): `List`, `Resources`,
    `CheckEnv`, `Create`, `Update`, `Delete`, `Start`/`Stop`/`ForceStop`/`Restart`/`Power`,
    `ListSnapshots`, `CreateSnapshot`/`ApplySnapshot`/`DeleteSnapshot`/`SnapshotAction`,
    `Logs`, and `ConsoleInfo` (noVNC path & URL).

- **Pluggable `service.ActionCaller` & `service.ActionAPI`** (`service/action.go`):
  - Allows direct `*ikuaiapi.ActionClient` calls and custom adapters (such as
    cross-network Agent RPC proxies) to share the exact same `DockerService` and
    `VMService` implementations.

- **`APIError` classification & sentinel helpers** (`errors.go`):
  - Added `IsNotFound()`, `IsConflict()`, `Is(target)` cause matching (preserving
    `Unwrap() -> *BizError` type identity), and sentinels
    `ErrActionCredentialsRequired`, `ErrResourceInUse`, `ErrNotFound`.

## v1.3.5 — 2026-11-25

Four fixes from the nil-context / constructor / log-gate audit plus
renderer error propagation, a dependency refresh onto oekit pkg v0.56.0 /
logx v0.12.1, and release hygiene: SDKVersion now tracks the shipped tag
(it had been left at 1.3.3 through the v1.3.4 tag). No public API change.

### Fixed

- **A nil context no longer panics.** `Get`/`Post`/`Put`/`Patch`/`Delete`/
  `Do` and `Close` dereferenced the ctx directly (`context.WithTimeout`
  panicked with "cannot create context from nil parent"; `Close` panicked
  on `ctx.Err()`), so a caller passing `nil` — an easy mistake whose panic
  surfaced far from the call site — crashed the process. Entry points now
  normalise through `contextx.OrBackground` (pkg#529, the oekit matrix
  contract `nil_ctx_treated_as_background`): nil becomes
  `context.Background()`, while cancelled or expired contexts pass through
  untouched. Regression tests cover the request path and `Close`.

- **`SetLogLevel` now actually filters.** It only wrote `minLevel`, and
  the sole reader `enabled()` was never wired into the log exit `logCtx`,
  so the public API was a silent no-op: the level floor promised in
  `doc.go` never applied and every event reached the backend regardless
  (a `warn` default floor still emitted `debug` events). `logCtx` now
  gates each event through `enabled()` — default floor stays `warn`,
  `LogLevelNone` silences even errors — and `minLevel` becomes an atomic
  word, because once the gate sits on the request path `SetLogLevel`
  writes from the caller's goroutine while every request goroutine reads
  it. Regression tests cover both the floor semantics and the race.

- **`WithHTTPClient(nil)` fails fast at construction.** The option
  replaces the default client wholesale, and `NewClient` then
  dereferenced `c.HTTPClient.Transport` — a nil-pointer panic deep in the
  constructor, far from the option that caused it. The constructor now
  validates after the option loop and returns the new sentinel
  `ErrNilHTTPClient` (oekit constructor-time fail-fast, pkg#356 style).

- **Renderer write errors are no longer swallowed.** The key-value header
  line and the "columns hidden" footer (written from a deferred
  `Fprintf`) dropped their write errors, so a broken pipe could produce a
  truncated table together with a nil error. Both now propagate — the
  footer keeps the table's own error primary — and the list loop checks
  its writes too (tabwriter is infallible today, so that branch is
  defensive). Regression tests drive a writer that fails on exactly one
  named line.

### Changed

- **The retry back-off wait is now interruptible through
  `timex.SleepContext`** (pkg#530/#550) instead of a hand-rolled
  `select { ctx.Done / time.After }`: cancellation lands immediately rather
  than after the full delay, and the timer is stopped on return instead of
  ticking until it fires.

- **Dependencies**: `oekit/pkg` v0.46.0 → v0.56.0, `oekit/logx` v0.10.0 →
  v0.12.1. No API change on any path this SDK uses; the full suite
  (including `-race`) is green, the zero-third-party dependency gate passes
  and `make generate` shows no drift.
  - The BREAKING changes in this range were checked against this SDK and do
    not touch it: `pkg` v0.48.0 finally removed the deprecated
    `errors.Errorf` shim (this SDK uses `fmt.Errorf` and
    `pkg/errors.Wrap`/`Newf` only), and `logx` v0.11.0 deleted its shutdown
    compat layer (this SDK shuts down through its own `Close`).
  - `pkg` v0.56.0's `encoding` re-baselining (plain entries decode to
    `float64`, stdlib-shaped) does not apply: this SDK decodes through
    stdlib `encoding/json` directly, never `pkg/encoding`.
  - Upstream fixes riding along: `httpjson` exponential-backoff overflow
    guard (`>=` criterion, pkg#549) and Retry-After handling already used
    via `RetryAfterTransport`; `logx` `Delegating` level-generation cache
    key (logx#238) means `SetLogLevel` after `logx.Delegating` can no longer
    be filtered out by a stale cached level.

### Docs

- **The `switch`/`downstream` query-field divergence is settled in
  `AGENTS.md`.** This SDK sends `device`; ikuai-cli sends `KEYWORDS`.
  Two independent on-device OpenAPI exports (4.0.222) agree the official
  parameters are `filter/key/pattern`, `KEYWORDS` appears in none of
  them, and 4.0.110 wires no filter at all on these endpoints — the
  contract keeps `device`.

## v1.3.4 — 2026-11-14

Three defensive-fix batches from the deep audit. No public API change:
every exported symbol keeps its signature and semantics. The one
behavioural narrowing — `APIError.RetryAfter` is now captured from 429
responses only — is called out under Fixed.

### Fixed

- **Response bodies are read through a 64MiB cap.** `check` used an
  unbounded `io.ReadAll`, so a hostile or broken endpoint could grow the
  process heap at will (oekit's `httpjson` caps the same read at 64MiB —
  "异常服务端刷屏防内存放大" — and treats an unbounded read as a defect).
  The read now probes one byte past the cap, fails fast with an explicit
  `response body exceeds 67108864 bytes` error instead of parsing a
  truncated body, and — same shape as `httpjson`'s 200-rune DoJSON
  summary — raw bodies entering error messages are summarized to 200
  runes plus the original byte count, so an error page can no longer
  ride wholesale into every log line that prints the error. A body that
  lands exactly on the cap still parses normally (guard-rail test).

- **Retry-After overflow no longer produces a bogus retry hint.** The local
  `parseRetryAfter` multiplied unbounded delta-seconds into
  `time.Duration`; `Retry-After: 18446744074` (~584 years) wrapped to
  ~290ms, which passed the "≤5min is trusted" gate in
  `httpjson.SelectRetryDelay` and was honoured verbatim — the client
  retried immediately for a hint that said "come back in 584 years".
  Capture now goes through `httpjson.RetryAfterTransport` (the upstream
  single source, overflow-safe since `pkg` v0.44.0): a fresh
  `httpjson` sink is installed per attempt in `doOnce`, the transport
  writes the parsed hint into it, and `check` reads it back. The hand
  parser is deleted. Note the narrowing: `APIError.RetryAfter` is now
  populated from **429** responses only (the transport's capture scope);
  previously any ≥400 status was parsed from the header. Regression
  tests cover the overflow value, HTTP-date, and unparseable forms.

- **CJK table columns no longer drift.** `displayWidth` counted runes,
  so `主网关` measured 3 while a terminal renders it across 6 columns,
  and `text/tabwriter` measured the same way — every column after a
  Chinese cell shifted left. `displayWidth` now returns terminal
  columns (fullwidth CJK two, combining marks and controls zero), and
  `arrayTable`/`keyValue` align through a local `writeRows` instead of
  `tabwriter` (same shape: two-space gutter, no trailing padding).
  `list` keeps `tabwriter` — it has no tab-separated columns to align.
  Regression tests assert both tables' columns start at the same
  terminal column, with a referee width independent of the
  implementation.

### Changed

- **Dependencies**: `oekit/pkg` v0.41.0 → v0.46.0, `oekit/logx` v0.8.12 →
  v0.10.0, and the transitive `oekit/core` v0.13.5 → v0.14.2. No API change
  on any path this SDK uses; the full suite (including `-race`) is green,
  the zero-third-party dependency gate passes and `make generate` shows no
  drift.
  - The two upstream BREAKING changes in this range were checked against
    this SDK and do not touch it: `pkg` v0.45.0 removed `errors.Errorf`
    (this SDK only uses `fmt.Errorf` and `pkg/errors.Wrap`), and `logx`
    v0.10.0 turned `BaseLogger.Level` into an `AtomicLevel` (this SDK never
    touches `.Level`; it gates levels through its own `SetLogLevel`).
  - The `go` directive moves 1.24.0 → 1.26.0, the floor both dependencies
    now require.

## v1.3.3 — 2026-11-08

Dependency refresh onto the current oekit releases, plus release-hygiene
fixes that had been sitting in the tree since v1.3.2 shipped.

### Changed

- **Dependencies**: `oekit/pkg` v0.28.0 → v0.37.1, `oekit/logx` v0.7.1 →
  v0.8.6, and the transitive `oekit/core` v0.9.2 → v0.13.1. No API change on
  any path this SDK uses; the full suite (including `-race`) is green.

### Fixed

- **The version constant now matches the release it ships in.** v1.3.2 was
  tagged without bumping `SDKVersion`, so the released binary reported
  "1.3.1" while the tag said v1.3.2. The constant is corrected here, and the
  v1.3.2 section below documents what that release actually contained.

- **`codegen/main.go` import ordering** was not gofmt-clean. The CI
  formatting gate only covers the generated `service/` tree, so the drift in
  the generator itself went unnoticed.

## v1.3.2 — 2026-10-26

Two structural batches from the deep architecture audit. No public API
change: every exported symbol keeps its signature and semantics.

### Changed

- **`client.go` split by concern.** The file had grown to 692 lines and 14
  responsibilities. It is now four files with one job each:

  - `envelope.go` — `SanitizeNil` plus the response-envelope contract
    (code-ok predicate, `data`/`results`/`rowid` precedence). The wire
    protocol now lives in one place instead of being interleaved with
    transport code.
  - `retry.go` — `doWithRetry` / `shouldRetry` / `backoffDelay` /
    one-sided jitter / `parseRetryAfter` and the retry constants.
  - `dryrun.go` — one `dryRunPreview` implementation replacing three
    hand-rolled preview maps in `Do`/`Get`/`doPayload` that could drift
    apart.
  - `client.go` keeps construction, options, the verb methods, header/URL
    wiring, and the logging/metrics plumbing.

  `FormatQuery` keeps its signature for compatibility but now delegates to a
  package function; the receiver was unused.

- **The generator parses the catalog with `go/ast` instead of regex
  scraping.** `parseCatalog` uses `go/parser` and decodes each entry
  field-by-field, so unknown or duplicate keys now fail loudly instead of
  being silently dropped. The old `[^{}]*` pattern could not see nested
  literals and hard-coded field order.

- **The generator aliases the runtime endpoint type** instead of keeping a
  hand-copied `V4Endpoint` struct, so a field added upstream can never drift
  from the generator's view of it.

- **Generated output is now gofmt'd by the generator itself**, which turns the
  generated-code CI gate into a strict no-op instead of a formatting diff
  after every regeneration.

### Fixed

- **Dry-run with a nil output pointer** could attempt to unmarshal into a nil
  destination. The unified `dryRunPreview` path returns the preview without
  touching the output value.

### Verification

Regenerating three times produced a byte-identical `service/` tree (diff =
0); the ast-parsed catalog produced the same service layer as the regex one
after gofmt. The full test suite and an example dry-run smoke test are
green.
## v1.3.1 — 2026-10-26

Dependency refresh plus one behavioural fix found while aligning with the
current oekit releases.

### Changed

- **Dependencies**: `oekit/logx` v0.7.0 → v0.7.1, `oekit/pkg` v0.13.0 →
  v0.28.0. No API change on any path this SDK uses.

- **Retry-After hints are now clamped** by `oekit/pkg/httpjson.SelectRetryDelay`
  instead of being trusted unconditionally. A hint is adopted only when it is
  ≤ MaxServerRetryAfter (5 minutes) or shorter than the local exponential
  curve; `APIError.RetryAfter` still carries the raw hint for callers that
  want to make their own call. Previously a pathological header such as
  `Retry-After: 86400` would park a retrying client for a day. A regression
  test locks both directions of the clamp.

## v1.3.0 — 2026-10-18

Adopts the oekit v0.13 / v0.7 releases. One change is visible to callers;
the rest brings this SDK into line with a rule it was previously working
around.

### Fixed

- **Retry back-off could fire before its own baseline.** The delay was
  fully jittered into [0, d], so a retry scheduled for a 4-second back-off
  could fire three milliseconds later. Under a failing router — the one
  moment back-off exists for — every client doing that at once turns into a
  retry storm exactly when the device can least absorb it. The jitter is now
  one-sided via `mathx.Unstable.UpwardDuration`, giving [d, d*(1+0.25)]:
  never earlier than the exponential baseline, still spread enough that
  clients do not resynchronise. `TestBackoffNeverShorterThanBaseline` locks
  the lower bound; `TestBackoffSpreadsClients` locks the upper purpose.

### Changed

- **Dependencies**: `oekit/pkg` v0.11.0 → v0.13.0, `oekit/logx` v0.6.0 →
  v0.7.0. No breaking API change affects this SDK; logx's one breaking
  change (`ParseLogLevel` now returns an error) is on no path used here.

- **One errors package in the process.** `oekit/pkg/errors` v0.12.0 added
  `New`/`As`/`Is`/`Unwrap` with the standard library's shapes, which removes
  the reason this SDK still imported the standard library alongside it. The
  sentinels and every match now go through the oekit package, so the "same
  process, one errors package" rule holds without a caveat. The `errors.Is`
  and `errors.As` contracts callers already rely on are unchanged.

### Not adopted

- `pkg/jsonrepair` was evaluated and rejected. It repairs LLM output —
  stripping markdown fences and extracting an object out of prose — which is
  the wrong behaviour for a router response. The firmware emits well-formed
  JSON apart from the bare `nil` tokens `SanitizeNil` already handles;
  letting a repairer normalise the payload would obscure a malformed
  response rather than surface it.

### Documentation

- `doc.go` documents redacting SDK logs by key through `logx.WithFilter`,
  for callers whose URLs are themselves sensitive.

## v1.2.0 — 2026-10-18

Two independent bodies of work landed here.

**Query and body-contract correctness**, ported from a field-verified
survey of the iKuai v4 surface. The headline fix is that paging silently
did not work.

**Adoption of the oekit engineering contract**, so that errors and logs
from this SDK are understood by an oekit service with no adapter in
between. That part is breaking; see Compatibility.

### Breaking changes

- **`Client.Close()` → `Client.Close(ctx context.Context) error`.**
  Follows the oekit lifecycle rule: a context bounds the shutdown, the
  error is returned instead of swallowed, and repeated or concurrent calls
  return the first result without redoing the work.

  ```go
  // before
  defer client.Close()
  // after
  defer func() { _ = client.Close(context.Background()) }()
  ```

- **`WithLogger(fn func(format string, args ...any))` is removed.** The
  printf-style callback has no place in the kv logging contract. Logging
  now goes through the oekit `logx` facade; call `logx.UseSlog("svc")` (or
  `logx.SetDefault`) once in `main` and the SDK follows.

- **`NewDefaultLogger(LogLevel) Logger` and the `Logger` interface are
  removed** from this package, along with `Client.Logger`. Use
  `logx.NewStdLogger` / `logx.UseSlog` and, for per-client narrowing,
  `WithStructuredLogger(logx.Logger)`.

- **`output.Options` → `output.RenderOptions`.** A bare `Options` type
  collides when two packages are co-imported; every options type in this
  repo is now package-qualified.

- **No exported identifier was renamed except the three above.**
  `APIError`, `NetworkError`, `IsAuthFailure`, `IsPermissionFailure`,
  `Remedy`, `CoerceBody`, `CreateBody`, `UpdatePayload` and the service
  layer are unchanged, so most callers only need to touch `Close`.

### Fixed

- **Pagination sent the wrong key.** Every generated `List<Name>` helper
  sent `page_size=<n>`. The v4 request contract names that parameter
  `limit`; `page_size` is ignored by the router, so paging was a no-op and
  callers silently received an unpaged result. `codegen` now emits
  `limit`, and `service/codegen_test.go` asserts that `page_size` never
  appears. The Go-side `PageSize` field is unchanged, so this is a
  behaviour fix with no source-level migration for callers.

- **`PageInfo` could not read the page size back.** Firmware echoes either
  `page_size` or `limit` depending on the revision; `PageInfo` only had the
  former. It now decodes both and `PageInfo.Size()` prefers `page_size`,
  falling back to `limit`.

- **Sorting was reversed on the security and advanced-service
  collections.** Almost everywhere the contract is `order=<direction>` and
  `order_by=<field>`. Those two groups want the opposite pairing, so the
  SDK was sorting by a column literally named `asc`/`desc` — on 13
  endpoints, with no error raised. `V4Endpoint.SortFlipped` records the
  exception and `codegen` translates it. `Order` still means the direction
  and `OrderBy` still means the field on every endpoint, so no caller
  change is needed.

### Added

- **oekit error contract.** Every `APIError` now embeds an oekit
  `BizError`, so `oekerrors.AsBizError` — and therefore `mw.Fail` — sees a
  business code and an HTTP status instead of falling through to a
  generic 500. The iKuai code becomes the business code; `StatusFor`
  derives the status (3001 → 400, 3007/1008 → 401, 10014 → 403), and a
  status the router actually sent always wins. SDK-local validation
  failures use the 4xxx business-code band, so "the SDK refused to send
  this" stays distinguishable from "the router said no".
  `APIError.Unwrap()` exposes the embedded `BizError` to keep the chain
  intact; `AsBizError` is re-exported for callers that do not want to know
  which layer produced the error.

- **Package-level sentinel errors** (`ErrInvalidToken`, `ErrNotConfigured`,
  `ErrRequiredField`, `ErrUnknownObjectGroup`, `ErrEmptyResponse`,
  `ErrNoObject`, `ErrNoSchema`) so local failures are matchable with
  `errors.Is` instead of only by message text.

- **Structured logging through `logx`.** The package logger is
  `logx.Delegating("ikuai-api")`, resolved on every call, so a consumer's
  `logx.SetDefault` in `main` is picked up without this package choosing a
  backend or hard-coding a service name. Events are kv-style and carry the
  request context, so a trace id attaches automatically. `SetLogLevel`
  controls the floor for the SDK's own events.

- **Dependency gate.** `make zero-dep` and a CI job enforce that only
  `github.com/oekit/*` may appear in the module graph. `go mod tidy` keeps
  it at exactly two direct requires (`oekit/logx`, `oekit/pkg`) — logx
  pulls hertz only through its `hlog` backend, which this SDK does not
  import.

- **Per-endpoint body contracts (`V4Schemas`).** 73 endpoints now carry
  their create defaults, update allowlist and required fields (36 with an
  allowlist, 39 with required fields). `CreateBody` fills a create payload
  in (returning a deep copy, so no caller shares structure with the table)
  and reports a missing required field locally instead of surfacing it
  later as a 3001. `Schema`, `SchemaPaths` and `V4Schema.AllowsField`
  expose the contract for inspection.

  The firmware's own inconsistencies are reproduced rather than
  normalized, because normalizing them breaks the write — see
  `skills/writing.md` for the list.

- **`UpdatePayload` consults the schema.** Passing `nil` for the allowlist
  now applies the endpoint's recorded allowlist instead of keeping
  everything. An explicit `keep` list still wins. This is a behaviour
  change for callers that previously passed `nil`.

- **Per-endpoint query contracts.** `V4Endpoint.Query` carries a compact
  spec (`ParseQuerySpec`) describing the dialect an endpoint actually
  speaks plus its extra required/optional parameters. `codegen` turns each
  spec into a typed `Query<Name>(ctx, *<Name>QueryOptions)` helper that
  builds the exact query string and rejects incomplete requests before they
  reach the network. Six dialects are modelled: `paged`, `legacy`
  (`TYPE`/`LIMIT="<offset>,<count>"`/`OFFSET`/`ORDER`/`ORDER_BY`), `mixed`
  (lowercase paging with uppercase `KEYWORDS`/`FINDS`), `window`
  (`starttime`/`stoptime`), `none`, and `load`
  (`datetype`/`start_time`/`end_time`/`math`). 20 endpoints carry a spec.

- **Missing endpoint.** `/log/url-visits` (GET, DELETE) was absent from the
  catalog; it is now present, with its `pattern`/`starttime`/`stoptime`
  contract recorded.

- **`fields.go` — the write-body conventions, encoded.** `Enabled` /
  `ParseEnabled` (`"yes"`/`"no"`, never a JSON boolean), `CoerceBody` and
  the `IntegerAPIFields` allowlist (only documented fields become numbers,
  so an SNMP community of `"161"` or a VLAN name of `"0010"` survive),
  `AddressValues` (the `{"custom":[...],"object":[...]}` selector pair),
  `ObjectGroup` / `TimeObjectGroup` / `WeekSchedule` (`group_value`
  members), `FirstObject`, `MergeBody`, and `UpdatePayload`.

- **`session` package.** Credential persistence with atomic `0600` writes,
  environment fallback (`IKUAI_API_BASE_URL` / `IKUAI_API_TOKEN`, also
  honouring the `IKUAI_CLI_*` spellings), explicit source reporting, and
  `NormalizeBaseURL`.

- **`output` package.** Table and JSON rendering with column selection,
  timestamp humanization, whole-column dropping for narrow terminals, and
  flattening for the firmware's selector and object-group structures.

- **Actionable error codes.** `APIError` gained `Remedy()`,
  `IsAuthFailure()` (3007, 1008), `IsPermissionFailure()` (10014) and
  `IsBadRequest()` (3001). Code 10014 was previously unmapped.

- **Agent-facing docs.** `AGENTS.md` (the repo's hard rules), `llms.txt`,
  and `skills/` — `SKILL.md`, `monitoring.md`, `writing.md`, `rendering.md`.
  Package documentation moved to `doc.go`.

### Sub-resource routing

The catalog stores paths as strings, which cannot express a resource that
lives under a parent — WireGuard peers belong to a tunnel. The generator
now understands `{placeholder}` segments:

- `{tunnel_id}` names a parent and is bound to a leading `int64` argument.
- A trailing placeholder (e.g. `{peer_id}`) is bound to the `id` argument
  that Get/Update/Patch/Delete already take, and those verbs no longer send
  `?id=` as well.

```go
api.Vpn().ListVpnWireguardPeers(ctx, opts)
api.Vpn().GetVpnWireguardPeer(ctx, tunnelID, peerID)
api.Vpn().CreateVpnWireguardPeer(ctx, tunnelID, body)
api.Vpn().DeleteVpnWireguardPeer(ctx, tunnelID, peerID)
```

An endpoint whose path ends in a placeholder gets no `List` helper — there
is no collection at that path. Endpoints without placeholders generate
exactly what they did before, which `TestFlatEndpointsAreUnaffected` locks.

- **Object groups and DHCP contracts.** `V4Schema` gained three fields
  the earlier shape could not express:

  - `UpdateDefaults` — some endpoints genuinely differ per verb. A DHCP
    service create writes no `opt_type*` fields at all, while an update
    must send twelve of them (eleven defaulting to 0, `opt_type121` to 2).
    Sending one verb's body to the other reconfigures options nobody
    touched.
  - `Mirror` — the VLAN endpoint treats its rule name and display name as
    one field and copies one onto the other unconditionally, so
    `UpdatePayload` does too.
  - `DropBlanks` — an option value that came back from the router as an
    empty string is dropped rather than re-sent, because the firmware reads
    `""` as "no option configured", not "unchanged". A blank the caller
    supplies is left alone.

  `UpdatePayload` applies them in the firmware's own order: read-back →
  drop blanks → caller updates → create defaults → update defaults →
  allowlist → mirrors.

- **Object-group reverse lookups.** Every object group answers "which rules
  reference this group" on a `/{group}/ref` sub-path with a `group_name`
  query parameter. That is 7 endpoints and a new `DialectRef`, which takes
  one required name and no paging.

- **Read-back normalization on update.** Three more firmware behaviours are
  now modelled, all of which silently corrupt an update rather than
  failing loudly:

  - `DropSuffix` — the routing endpoints return a derived `_int` companion
    for several fields and reject a body carrying one back.
  - `NormalizeSelectors` — an empty selector pair read back as
    `{"custom":{},"object":{}}` is rewritten to the array form the firmware
    wrote, because it rejects the object form on the next write.
  - `id` is now dropped unconditionally, not only when the endpoint
    declares an allowlist. The firmware rejects it on any update.

  `UpdatePayload` decodes with `json.Number` rather than `float64`. A row
  id or counter that round-trips through `float64` comes back altered, and
  an update sends whatever came back — so the corruption used to land on
  the router. `TestReadModifyWriteKeepsLargeIntegers` locks it.

- **More endpoint contracts.** Static routes, DNS configuration, the DHCP
  access-control rule sets and their modes, the security singleton configs
  (MAC mode, advanced, secondary route) and CPU frequency now carry
  contracts. That brings the table to 73 endpoints.

### Verified against hardware

Every entry below was probed against a live iKuai OS 4.x router, and three
of the results contradicted what the SDK previously shipped. A 404 from
this firmware comes back as an HTML body, not the usual JSON envelope, so
"unknown path" and "feature absent" are distinguishable.

**Fixed — the VPN server path was wrong.** `/vpn/pptp`, `/vpn/l2tp` and
`/vpn/openvpn` all 404. The configuration lives at `/vpn/<proto>/services`,
which returns it. Server-side VPN configuration was therefore unreachable
through this SDK. `/vpn/ikev2/services` also 404s on this firmware, but
that is the feature being absent, not the path being wrong — it now follows
the same shape as the others.

**Fixed — two object groups were misnamed.** `/ipv6-objects` and
`/protocol-objects` 404; `/ip6-objects` and `/proto-objects` answer. The
other five object groups were already correct. The `ref` sub-paths moved
with them.

**Removed — four AC entries that never existed.** They sat at the API root
(`/services`, `/clients`, `/peers`, `/ref`) and all 404. The controller's
endpoints are `/network/ac/services` and `/network/ac/ap-config`, which the
network group already carried correctly, so the four root-level entries are
gone rather than relocated on a guess.

**Confirmed — pagination.** The `page_size` → `limit` correction is real.
Against a populated online-client collection:

| query | rows returned |
|-------|---------------|
| `limit=1` | 1 |
| `limit=3` | 3 |
| `limit=5` | 5 |
| `page_size=1` | every row |
| `page_size=3` | every row |
| `page_size=5` | every row |

Page 2 returns a different slice, while the same page requested with
`page_size` repeats page 1 exactly. The old spelling was ignored outright.

**Corrected — the sort pair was never reversed.** This release had carried
a `SortFlipped` marker asserting that the security and advanced-service
collections pair their sort keys the other way round, on the strength of an
independent CLI's flag mapping. Hardware says otherwise. On a security collection with several rows:

| query | result |
|-------|--------|
| `order=desc&order_by=id` | highest id first — descending |
| `order=asc&order_by=id` | lowest id first — ascending |
| `order=id&order_by=desc` | no rows |
| `order=id&order_by=asc` | no rows |

The standard pairing works on security collections exactly as it does
everywhere else, and the reversed pairing returns nothing at all. Translating the
keys would have silently emptied every security and advanced-service list.
The marker is removed; every collection now uses `order=<direction>` and
`order_by=<field>`.

**Fixed — token validation rejected every real token.** `ValidateToken`
required 32 hex characters. A current 4.x router issues a base64 token
(32 characters, decoding to a UUID prefix), so the check rejected tokens
that authenticate fine. Verified: the base64 token passed every endpoint
while failing validation. Both shapes are accepted now, and the check is
explicitly a shape check rather than a pre-authentication.

**Fixed — eleven writable fields were being dropped by the update
allowlists.** Every allowlist was cross-checked against live responses.
The router returned fields the allowlist omitted, so a read-modify-write
would clear them silently:

| endpoint | field that was dropped |
|----------|------------------------|
| `/system/remote-access` | `open_ftp`, `ftp_port`, `ftp_access` |
| `/security/advanced/config` | `limit_tcp2p`, `limit_tcp2p_num`, `limit_udp2p`, `limit_udp2p_num` |
| `/security/secondary-route/config` | `time` |
| `/vpn/openvpn/services` | `auth` |
| `/network/dhcp/static` | `termname` |
| `/system/backup-auto` | `tagname` |
| `/advanced-service/samba-config` | `interface` |

All seven allowlists now carry them. Thirteen fields were confirmed
read-only and deliberately stay out — hardware readouts under
`/system/cpufreq`, and `available`/`status` on the DHCP service list —
because the router computes them and rejects them on write.

**Fixed — a third response envelope shape.** Alongside `data` and
`results`, several endpoints answer `{"<group>_data": [...],
"<group>_total": n}`: the object groups (`/ip-objects` → `ip_data`) and the
DHCP static list (`static_data`). `FirstObject` did not recognise it, so a
read-modify-write on those endpoints would have handed back the wrapper —
counters included — as if it were the row.

**Confirmed — action endpoints.** All eleven `:start` / `:stop` /
`:restart` / `:sync` / `:check` / `:start` / `:restore` endpoints answer
`{"message":"Success"}` under POST. They 404 under GET, so a GET-based
sweep reports them as missing; they are correct.

**Full sweep.** 147 of 155 GET-addressable endpoints answer 200. The
remaining eight are the five action endpoints above (POST-only), the two
IKEv2 endpoints, and `/vpn/wireguard`, which answers 200 with
"Access denied" — the feature is disabled on this firmware, and the path
is right.

**Fixed — SDK-local validation errors answered 500.** An error the SDK
raises before anything reaches the router carries neither an iKuai code nor
a router status, so the status fallback assumed the server had failed and
produced HTTP 500. Missing options, a page number of zero, an endpoint
absent from the catalog — all client mistakes, all reported as server
errors. They now answer 400. This matters most in an oekit service, where
`mw.Fail` turns that number straight into the response: a bad call would
have blamed the server and tripped alerting for a request never sent.

**Verified — the write path, end to end.** The read path had been checked
against hardware; the write path had not. A reversible cycle on an empty
object group — create, read back, update, read back, delete — exercises
every layer the SDK adds between a caller's map and the wire:

```
CreateBody → {"group_name":…,"group_value":[{"ip":"10.255.255.10"},…]}
POST       → {"message":"Success","rowid":1}
read back  → byte-for-byte what was sent; the group_value encoding is accepted
PUT        → {"message":"Success"}   (id dropped, as documented)
DELETE     → {"message":"Success"}   → group empty again
```

The same cycle on `/time-objects` confirmed the schedule encoding, Chinese
comments included. A row comes back as exactly
`{group_name, group_value, id, ref_count}`, so `ref_count` is a computed
counter: the seven object-group allowlists, previously empty, now name
exactly `group_name` and `group_value`.

**Not verifiable on this device.** The legacy uppercase dialect and the
`/auth/online-users` mixed dialect could not be settled: `downstream`,
`cameras` and `switch` are empty here, so both spellings return an empty
result and nothing can be distinguished. They stay encoded as documented.

### Changed

- The endpoint count is now 152 (was 151) with `/log/url-visits` added.
- `codegen` reuses the parent package's `ParseQuerySpec` instead of
  re-parsing the spec grammar, so the catalog syntax has one
  implementation.
- Generated `Query<Name>` options no longer repeat a parameter their
  dialect already covers (e.g. `limit` on a paged endpoint).

### Compatibility

- Wire-format changes: list queries now send `limit` rather than
  `page_size`, and security / advanced-service list queries send the
  reversed sort pairing. Both are the point of this release.
- `V4Endpoint.Load` is deprecated in favour of `Query: "load"` but is still
  honoured and decodes as `DialectLoad`.
- The SDK is no longer standard-library-only. It depends on two oekit
  modules, and no third-party require is permitted; `make zero-dep`
  enforces that.

## v1.1.1 — 2026-08-01

Documentation and housekeeping on top of v1.1.0; no behaviour change.

### Changed
- README now documents the v1.1.0 observability features (`WithMetrics`,
  `WithStructuredLogger`, `SDKVersion`) and the `IsRetryable()` / `RetryAfter`
  error-model additions.
- `example/main.go` demonstrates `WithMetrics` + `WithStructuredLogger` and
  prints collected stats; removed a duplicated code block.

### Removed
- `internal.NormalizeAddr` and `V4EndpointsByGroup` — exported helpers with
  no internal or external callers.

## v1.1.0 — 2026-07-31

Production hardening of the HTTP client layer: observability wiring, retry
safety, and retryability introspection. Additive — all v1.0.x callers keep
working.

### Added

- `SDKVersion` constant ("1.1.0") for runtime version introspection.
- `WithMetrics(*Metrics)` wires the existing (previously dead) `Metrics`
  collector into every request: `doOnce` now times each call and records
  duration + outcome. Read via `Client.Metrics()` / `Metrics.GetStats()`.
- `WithStructuredLogger(Logger)` attaches the leveled `Logger` interface
  from logger.go; retry / timeout / debug events flow through it. The
  printf-style `WithLogger` callback is retained for backward compatibility.
- `APIError.IsRetryable()` and `NetworkError.IsRetryable()` expose the
  SDK's own retryability judgement so applications can reuse it for custom
  retry loops or circuit breakers.
- `APIError.RetryAfter` carries the parsed `Retry-After` header (delta-seconds
  or HTTP-date) from 429/503 responses.

### Changed (behaviour)

- **Write operations are no longer retried on network errors.** Previously a
  POST/PUT/PATCH that failed at the transport layer was retried
  unconditionally, which risks duplicate writes since the request may have
  reached the router. Network errors are now retried only for idempotent
  verbs (GET/HEAD/OPTIONS/DELETE).
- `429 Too Many Requests` is now recognised as retryable, and `Retry-After`
  is honoured as the back-off when present.

### Compatibility

All v1.0.x callers continue to work. The write-retry change is a safety fix
that matches what a stateful router API actually requires; callers that
relied on retrying writes on transport errors should wrap the call in their
own idempotency guard.

## v1.0.1 — 2026-07-27

Brings the SDK to parity with `ikuai-cli` for the bits that v1.0.0
shipped as the generic `Do<Name>` / `Get<Name>` shape. The catalog
gains two optional fields that the codegen now understands.

### Added

- `V4Endpoint.Load` — marks monitoring load-style endpoints. The
  codegen now emits a typed `<Name>LoadOptions` struct plus a
  `Load<Name>` method that validates `DataType ∈ {hour, day, week,
  month}`, `Math ∈ {avg, max}`, `StartTime > 0`, `EndTime > 0` and
  `StartTime < EndTime`. Validation errors come back as
  `*ikuaiapi.APIError`. Covers `monitoring/cpu`, `memory`, `disk`,
  `cputemp`, `terminals`.
- `V4Endpoint.Action` — records the verb of action-style endpoints.
  The codegen now emits `Start<Name>`, `Stop<Name>`, `Restart<Name>`,
  `Sync<Name>`, `Restore<Name>`, `Check<Name>` instead of
  `Do<Name>(ctx, body)`. Covers 10 endpoints across `network`,
  `system` groups. No-body actions take no parameters; body-taking
  actions accept any JSON value.
- `Delete<Name>WithBody(ctx, body)` — companion to `Delete<Name>`
  for the rare cases that need a custom JSON body on DELETE (e.g.
  future catalog entries that target iKuai's body-style DELETE).
- `APIClient.Call` now forwards `params` to `DELETE` requests, so
  the `?srcfile=…` style of iKuai DELETE works through the escape
  hatch: `api.Call(ctx, "system", "backup", "DELETE", nil,
  map[string]string{"srcfile": "x"})`.
- `Client.FormatQuery` — small helper for callers that need to
  assemble a query string themselves.
- Per-group Field Hints comments appended to each generated
  service file (`service/<group>.go`). Covers 36 fields across
  `network` (NAT/DNAT), `objects`, `system`, `vpn`, `auth` groups.
  Hints live in `codegen/fieldHints` and can be expanded without
  regenerating from scratch.

### Changed

- `Delete<Name>(ctx, id)` now sends `?id=<n>` as a query parameter
  instead of `{"id": n}` in the JSON body. This matches what the
  iKuai firmware actually expects; the v1.0.0 body form was a
  no-op on the wire. Callers that need the body form can use the
  new `Delete<Name>WithBody`.
- `backup` in the catalog now has `DELETE` listed as a method
  (the missing verb that made `DELETE /system/backup?srcfile=…`
  unreachable through the typed helper in v1.0.0).

### Fixed

- The codegen's catalog parser was anchored to the end of the
  `Methods` array and therefore could not see trailing `Load: true`
  / `Action: "…"` fields. Reshaped the parser to scan the full
  composite literal so the new fields actually take effect.

### Compatibility

- All v1.0.0 callers continue to work. New helpers are additive;
  the existing `Get<Name>` / `Do<Name>` methods for non-Load,
  non-Action endpoints are unchanged.
- The Delete<Name> change is technically a wire change but matches
  what iKuai expects; switching to `Delete<Name>WithBody` is the
  escape hatch for the rare body-style DELETE.

## v1.0.0 — 2026-07-27

The first v4-only stable release. The entire v3 surface is gone, the
SDK is regenerated from a single source-of-truth catalog, and the
external dependency on `imroc/req/v3` has been removed in favour of
the Go standard library.

### Breaking changes

- v3 (`/Action/call` + `func_name/action/param`) is no longer
  supported. v3-compatible iKuai OS is end-of-life; the dual-version
  abstraction forced every caller to pick a client at compile time
  and was a recurring source of confusion.
- `ikuaiapi.NewClient(baseURL, user, pass)` is gone. The v4 API
  requires a Bearer token obtained from the router web UI, not
  username/password login. Replace with:

  ```go
  client, _ := ikuaiapi.NewClient("https://192.168.1.1",
      ikuaiapi.WithToken("<32-hex-token>"))
  ```

- `*ikuaiapi.V3ActionClient`, `*ikuaiapi.V4Client`, the v3
  `protocolForVersion` switch and the `Call(funcName, action, param)`
  helper have been deleted. Use the typed methods on
  `service.APIClient` or the `APIClient.Call` escape hatch.
- `types.BaseRequest`, `types.LoginRequest`, `types.BaseResponse` and
  every `*ShowResponse` wrapper struct are gone. v4 returns the
  payload directly under `data` (or `results`, or `rowid` for
  create-style endpoints), so the SDK normalises the envelope and
  hands callers `json.RawMessage`. Decode into your own struct.
- `concurrent.go`, `cache.go`, `utils/` are gone. Retry is built into
  the client (`WithRetry(3)`) and the response cache was an
  over-engineered workaround.
- `service.NewAPIClient` now returns a pointer (`*APIClient`) and the
  group accessors are `Network()` / `Monitoring()` / `System()` etc.
  The per-group fields are unexported.
- Errors are now `*ikuaiapi.APIError` and `*ikuaiapi.NetworkError`.
  The old `*ikuaiapi.SDKError` with `ErrorCode` enums is gone. Use
  `errors.As` to type-assert.

### Added

- `v4_catalog.go` is the single source of truth: **151 v4 REST
  endpoints** across 13 groups, merged from the previous SDK and the
  upstream `ikuai-cli` project so the SDK now exposes every path the
  CLI implements (including backup, upgrade, web-admin, AC, disks,
  files, system upgrade status/check/start).
- `codegen/` — a tiny generator that reads `v4_catalog.go` and writes
  one `service/<group>.go` per group plus `service/root.go`. Total:
  13 generated files, 151 typed methods, all generated. Re-run with
  `go run ./codegen` after editing the catalog.
- Every catalog entry becomes a typed method with a consistent shape:
  - Single GET → `Get<Name>(ctx) (json.RawMessage, error)`
  - Read-write → `List<Name>` / `Get<Name>` / `Create<Name>` /
    `Update<Name>` / `Patch<Name>` (if supported) / `Delete<Name>`,
    with a `<Name>ListOptions` struct that mirrors the iKuai
    pagination convention (`page` / `page_size` / `filter` / `order`
    / `order_by`).
  - Action endpoints → `Do<Name>(ctx, body)`.
  - `Create` returns the `rowid` parsed from the synthetic envelope.
- `APIClient.Call(ctx, group, name, method, body, params)` — the
  lowest-level escape hatch for endpoints the typed helpers do not
  cover yet.
- `ikuaiapi.ValidateToken(token)` — early check for the 32-hex
  format the router issues.
- `APIClient.Endpoints()` and `service.Path<Group>()` — runtime
  catalog discovery.

### HTTP layer

- `net/http` from the Go standard library. `go.mod` now lists **no
  external dependencies**.
- `SanitizeNil` normalises the iKuai firmware habit of emitting bare
  `nil` instead of `null` (tracks string state to avoid corrupting
  string content).
- Envelope normalisation: `data` (preferred) → `results` (monitor
  endpoints) → synthetic `{message, rowid}` envelope (create
  responses).
- Exponential-backoff retry with full jitter, default 3 attempts.
  Limited to idempotent methods (GET / HEAD / OPTIONS / DELETE) and
  to 5xx responses.
- Per-request timeout via `WithTimeout`. Same context controls
  cancellation.
- `WithDryRun(true)` returns a JSON preview of the request without
  contacting the router. Useful for scripting / verification.
- `WithRawMode(true)` returns the full envelope (including `code`,
  `message`, `rowid`).
- `WithInsecureSkipVerify(true)` is the default — iKuai routers use
  self-signed certificates. Pass your own `*http.Client` via
  `WithHTTPClient` if you need a custom CA or proxy.
- Error hints for codes 3001 (parameter), 3007 (token invalid) and
  1008 (session expired) are appended to `APIError.Message`.
- Bearer token auth via `Authorization: Bearer <token>`.

### Tests

- 22 unit tests covering:
  - `SanitizeNil` edge cases (CRLF, escaped quotes, identifier
    boundaries, nested arrays).
  - Token validation.
  - Envelope handling for `data`, `results`, `rowid` and bare `nil`.
  - Retry on 5xx with back-off.
  - Dry-run mode (no router traffic).
  - Pagination query string assembly.
  - Network-error wrapping.
  - `Call(group, name, …)` round-trip for **every** catalog entry.
  - List/Create/Delete shaped methods (rowid, `id` in body).

### Files

- 86 files changed.
- Removed: `v3_action.go`, `v3_catalog.go`, `v4_rest.go`, `protocol.go`,
  `concurrent.go`, `cache.go`, `types/` (17 files), `service/`
  (15 v3-style files), `utils/`, `git-commit.sh`, old tests.
- Added: `codegen/`, `service/<group>.go` (13 generated files),
  `service/codegen_test.go`, `example/main.go`, `LICENSE`.
- Rewrote: `client.go` (stdlib + retry), `auth.go` (token
  validation), `errors.go` (`APIError`/`NetworkError`), `version.go`
  (v4 only), `internal/util.go` (kept only `NormalizeAddr`),
  `Makefile`, `README.md`, `.gitignore`.

### Migration cheatsheet

```diff
- client := ikuaiapi.NewClient("http://192.168.1.1", "admin", "pass")
- client.Login(ctx)
+ client, _ := ikuaiapi.NewClient("https://192.168.1.1",
+     ikuaiapi.WithToken("<32-hex-token>"),
+     ikuaiapi.WithInsecureSkipVerify(true),
+ )

- api := service.NewAPIClient(client)
- api.System().GetHomepage(ctx) // returns *types.HomepageSysStat
+ api := service.NewAPIClient(client)
+ raw, _ := api.Monitoring().GetMonitoringSystem(ctx)
+ var overview map[string]any
+ _ = json.Unmarshal(raw, &overview)

- if err := client.Call(ctx, "webuser", "show", nil, &resp); err != nil { ... }
+ if raw, err := api.Auth().ListAuthUsers(ctx, nil); err != nil { ... }

- if e, ok := err.(*ikuaiapi.SDKError); ok && e.Code == ErrCodeNotLoggedIn { ... }
+ var apiErr *ikuaiapi.APIError
+ if errors.As(err, &apiErr) && apiErr.Code == 3007 { ... }
```

## v0.2.0 — earlier

Initial v3 / v4 dual-version SDK, `req/v3` HTTP client. Superseded by
v1.0.0.
