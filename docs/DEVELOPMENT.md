# Development

- [Development](#development)
  - [Build from source](#build-from-source)
    - [Run locally](#run-locally)
    - [Verifying Chroma UI is in use](#verifying-chroma-ui-is-in-use)
  - [Testing](#testing)
    - [Running Tests](#running-tests)
    - [Test Coverage](#test-coverage)
    - [Test Architecture](#test-architecture)
    - [Integration Tests (Docker)](#integration-tests-docker)
    - [Coverage Metrics](#coverage-metrics)
  - [Release readiness and post-review handoff](#release-readiness-and-post-review-handoff)

## Build from source

Shared themes and components come from [Chroma UI](https://github.com/githubixx/chroma-ui). This checkout pins the published tag `v0.8.0`, which embeds 55 themes, and serves bundled theme fonts locally. Normal builds fetch that exact version; no sibling checkout or local workspace is required.

For coordinated local changes to both projects, optionally create a workspace
outside either repository:

```sh
mkdir -p /tmp/vdradmin-chroma-work
cd /tmp/vdradmin-chroma-work
go work init /path/to/vdradmin-go /path/to/chroma-ui
export GOWORK=/tmp/vdradmin-chroma-work/go.work
```

Do not commit a local `replace` directive or a machine-specific workspace.
Shared themes, CSS, navigation, and optional JavaScript are embedded; VDR
templates and application static assets still need `--assets-dir`.
See [the theme guide](THEMES.md) for complete local overrides.

- **Go 1.26+** (see `go.mod`). If your distro packages an older Go version, install Go from [go.dev/dl](https://go.dev/dl/).
- `make` and `git`.

Arch Linux:

```bash
sudo pacman -Syu
sudo pacman -S --needed go make git
```

Build an Arch-ready binary with reproducible path handling:

```bash
make arch-build
./build/vdradmin-go --version
```

### Run locally

From the repository root, follow the [configuration instructions](INSTALLATION.md#configuration)
before starting the server. To build without starting it, use `make build`.

```bash
# Build and run
make run
```

Open <http://127.0.0.1:8080>. Direct loopback requests receive administrator
access without a login prompt. See [web access](SECURITY.md#web-access-and-password-storage)
before testing over a network or through a proxy.

### Verifying Chroma UI is in use

Inspect an actual executable, not the repository directory. From the repository
root, build and inspect a standalone binary:

```sh
GOWORK=off make build-web
go version -m ./build/vdradmin-go | grep github.com/githubixx/chroma-ui
```

This verifies the newly built binary; it does not identify an already-running
process. `make run` uses `go run`, which creates a temporary executable.

To check the running application's assets, select an explicit theme and run
`document.documentElement.dataset` in the browser developer console.
`themeSource: "bundled"` identifies a Chroma-embedded theme; `"custom"` identifies
a local replacement managed by Chroma, and `"system"` identifies System mode.
In the Network tab, disable caching and reload: `/ui/css/base.css` and the
`/ui/js/` helpers should load successfully. Explicit themes also load
`/themes/<id>/theme.css`; this retained URL does not imply the old implementation.
The additional `/static/css/base.css` and `/static/css/theme-compat.css` are
expected VDR-owned layouts and compatibility rules.

## Testing

vdradmin-go has a comprehensive test suite covering multiple testing strategies:

### Running Tests

```bash
# Run all tests (unit + race detection)
make test

# Run tests with coverage report (coverage.out and coverage.html)
make test-coverage

# Run timer domain tests or service concurrency tests
go test ./internal/domain -run TestTimer -v
go test -race ./internal/application/services -run 'Concurrent|Race' -v

# Compare UI screenshots and run browser interactions (requires Docker)
CHROMA_UI_DIR= bash scripts/test-e2e.sh

# Fuzz one parser at a time (optional, time-intensive)
go test -fuzz='^FuzzParseSVDRPResponse$' -fuzztime=5m ./internal/adapters/secondary/svdrp/
```

Go requires `-fuzz` to match exactly one target. To exercise other malformed
inputs, substitute `FuzzParseChannelID`, `FuzzParseEPGDescription` or
`FuzzParseTimestamp` from [fuzz_test.go](../internal/adapters/secondary/svdrp/fuzz_test.go).
Adjust `-fuzztime` for longer runs (for example, `10m`).

For protocol tests, see [Integration Tests](#integration-tests-docker).
The browser runner uses the pinned Chroma dependency by default. For coordinated
changes with a local Chroma checkout, explicitly set
`CHROMA_UI_DIR=/path/to/chroma-ui` instead; see the
[browser test guide](../test/e2e/README.md).

### Test Coverage

Historical snapshot: **250+ tests** across 7 packages (not a live count).

- **Unit tests**: Domain models, services, handlers, SVDRP protocol
- **Integration tests**: Real SVDRP protocol communication with testcontainers
- **Property-based tests**: Domain invariants using `testing/quick`
- **Fuzz tests**: SVDRP protocol parsing with Go 1.18+ fuzzing
- **Race detection**: Concurrent access validation (automatically enabled by `make test`)
- **Port contract tests**: VDRClient interface compliance validation
- **Browser regression tests**: Playwright theme screenshots and Chromium/Firefox
  interactions against isolated fixtures; see [the browser test guide](../test/e2e/README.md)

### Test Architecture

The test suite follows the same hexagonal architecture as the application:

- **Domain tests** (`internal/domain/*_test.go`): Model validation and business rules. [Property tests](../internal/domain/models_property_test.go) check channel IDs and numbers, weekday masks, timer bounds, recording paths and sizes across randomized inputs.
- **Port contract tests** (`internal/ports/vdr_contract_test.go`): Check consistent responses and error handling. In a `package ports` test, pass `RunVDRClientContractTests` a factory returning `(VDRClient, func())` for the client and cleanup. See the [working mock example](../internal/ports/vdr_mock_test.go).
- **Service tests** (`internal/application/services/*_test.go`): Use case orchestration with canonical mocks, EPG and recording caches, timer conflicts and recording grouping
- **Adapter tests** (`internal/adapters/**/*_test.go`): HTTP handlers, SVDRP protocol parsing, fuzz testing
- **Integration tests** (`internal/integration/svdrp_integration_test.go`): Full protocol validation with Docker containers
- **Race tests** (`internal/application/services/race_test.go`): Concurrent cache access and timer operations. Earlier testing exposed an unlocked read of `RecordingService.cacheExpiry`.

### Integration Tests (Docker)

These files use the `integration` build tag. If your editor reports
“No packages found”, configure `gopls` with `-tags=integration`.

Integration tests use testcontainers-go to spin up a real SVDRP stub server and verify:

- Channel list retrieval and parsing
- Timer CRUD operations (Create, Read, Update, Delete)
- Connection resilience and automatic reconnection
- Timeout handling and context cancellation
- Concurrent operations safety
- Timer collision detection
- Channel ID format parsing

```bash
# Run all integration tests (requires Docker)
go test -tags=integration ./internal/integration -v

# Run specific integration test
go test -tags=integration ./internal/integration -run TestSVDRP_RealProtocol_ChannelListRetrieval -v
```

### Coverage Metrics

Historical coverage snapshot (via `make test-coverage`):

- Domain: high coverage through unit and property tests
- HTTP handlers: ~36% (critical paths)
- SVDRP adapter: ~57% (protocol parsing)
- Archive service: ~31%
- Application services: ~47% (cache logic and orchestration)
- Port interfaces: ~79% (contract tests)
- Config infrastructure: ~32%

Note: Coverage percentages reflect tested code paths. Low percentages often indicate error handling paths that require specific VDR states to trigger.

## Release readiness and post-review handoff

Local workspace checks are not evidence of a portable release. The
non-publishing preflight is:

```sh
sh scripts/check-release-readiness.sh
```

It always disables workspaces, requires a versioned Chroma UI dependency
without a replacement, checks `go mod tidy -diff`, and verifies module
integrity. It never edits dependency manifests or publishes anything.
The current dependency is pinned to the published Chroma UI tag `v0.8.0`.

Go/UI CI, GoReleaser's pre-build hooks, and default Docker builders enforce
this gate rather than silently resolving an arbitrary library revision.
Explicit workspace development and `CHROMA_UI_DIR` Docker/browser builds
remain available. The library's own standalone CI can run independently.
No publishing workflow has been added to Chroma UI.

To update Chroma after code review, first push the chosen library commit.
Merging its branch, adding a version tag, or creating a GitHub Release is not
required. Set `CHROMA_VERSION` to the exact pushed commit hash or a published
tag/pseudo-version; Go resolves commit hashes to immutable pseudo-versions:

```sh
: "${CHROMA_VERSION:?Set the exact reviewed and pushed Chroma UI revision}"
GOWORK=off go get "github.com/githubixx/chroma-ui@$CHROMA_VERSION"
GOWORK=off go mod tidy
sh scripts/check-release-readiness.sh
GOWORK=off GOFLAGS=-mod=readonly go test -race ./...
GOWORK=off GOFLAGS=-mod=readonly go vet ./...
GOWORK=off GOFLAGS=-mod=readonly go build ./...
CHROMA_UI_DIR= bash scripts/test-e2e.sh
docker build -f deployments/Dockerfile -t vdradmin-go:reviewed .
```

Review the resulting `go.mod`/`go.sum` diff and browser reports before committing
VDR. Do not add a local `replace`, manufacture a version, or use a sibling
checkout to make a release check pass. No release, Git tag, commit, or push is
performed by the preflight or the commands above.

Releases are built via GitHub Actions (GoReleaser) when a semantic version tag is pushed (e.g. `0.1.0` or `0.1.0-rc.1`).
