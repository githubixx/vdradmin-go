# vdradmin-go

`vdradmin-go` is a web frontend for [VDR](https://tvdr.de/) written in Go using hexagonal architecture, clean code practices, and modern web technologies. It's inspired by [vdradmin-am](http://andreas.vdr-developer.org/vdradmin-am/index.html) but most probably wont implement every feature of `vdradmin-am`. This is really a very opinionated implementation of a VDR web frontend that mainly satisfies my needs ;-)

## Note

I'm using `vdradmin-go` on a daily basis and it has a comprehensive test suite (250+ tests with race detection, fuzz testing, and integration tests) to ensure quality. Still, the code isn't that mature. Expect bugs. Some features have beta quality, some only alpha quality and some elements might not work at all. So be careful especially with features that change something on the file system like deleting recordings and things like that!

This code was mainly generated with Claude Code (initial conversion of `vdradmin-am` Perl code to Go) and GPT-5.2 (everything else). Originally, I just wanted to see how far I can get converting the Perl code base of `vdradmin-am` (~7500 lines of code) to Go and more recent technologies. But it turned out it worked very well and got a useable application at the end.

## Screenshots

### Channels

![Alt text](screenshots/vdradmin-go_channels_01.png)

### Watch TV (Screenshot)

![Alt text](screenshots/vdradmin-go_watch_tv_01.png)

## Gallery

See [GALLERY.md](GALLERY.md) for theme screenshots.

## Goals

- **Modern Architecture**: Hexagonal (ports & adapters) architecture for maintainability
- **Clean Code**: Following Go best practices and SOLID principles
- **Modern UI**: [htmx](https://htmx.org/) for dynamic interactions, modern CSS, minimal JavaScript
- **Customizable**: Modular theme system with built-in light/dark themes and support for custom themes
- **Type Safety**: Strong typing with comprehensive error handling
- **Performance**: Concurrent operations, efficient caching
- **Security**: Secure authentication, input validation, HTTPS support
- **Observability**: Structured logging, metrics, tracing ready

## Architecture

vdradmin-go follows **Hexagonal Architecture** (Ports & Adapters): the domain and application logic stay independent of transport (HTTP) and integration details (SVDRP). This keeps use cases easy to test and adapters easy to swap.

- **Domain** (`internal/domain`): domain models + domain-specific rules/errors.
- **Application** (`internal/application`): use-cases/services that orchestrate domain logic and call ports.
- **Ports** (`internal/ports`): interfaces the application depends on (e.g. VDR client).
- **Adapters** (`internal/adapters`): concrete implementations of ports.
  - **Primary adapters** (`internal/adapters/primary/http`, `internal/adapters/primary/mcp`): web and MCP transports.
  - **Secondary adapters** (`internal/adapters/secondary/svdrp`): SVDRP client integration to talk to VDR.
- **Infrastructure** (`internal/infrastructure`): cross-cutting concerns like configuration.
- **Web UI assets** (`web/templates`, `web/static`): server-rendered templates + htmx + CSS/JS.

Typical request flow:

```plain
HTTP or MCP request → primary adapter → application service → port interface → secondary adapter (SVDRP) → VDR
```

For a detailed overview (including more diagrams and examples), see `docs/ARCHITECTURE.md`.

```plain
vdradmin-go/
├── cmd/
│   └── vdradmin-go/             # Application entry point (main)
├── internal/
│   ├── domain/                  # Domain models + domain errors
│   ├── ports/                   # Port interfaces (e.g. VDR client)
│   ├── application/             # Use cases / orchestration
│   │   ├── services/            # EPG, timers, recordings, autotimers
│   │   └── archive/             # Recording archive jobs
│   ├── adapters/                # Adapter implementations
│   │   ├── primary/http/        # HTTP server, handlers, middleware, HLS proxy
│   │   └── secondary/svdrp/     # SVDRP integration to talk to VDR
│   ├── infrastructure/
│   │   ├── config/              # Config loading + validation
│   │   └── theme/               # Theme discovery and management
│   └── integration/             # Container-based integration tests
├── web/
│   ├── templates/               # HTML templates
│   ├── themes/                  # Optional complete local theme overrides
│   └── static/                  # Frontend assets
│       ├── css/
│       └── js/
├── configs/                     # Example configuration(s)
├── deployments/                 # Docker + systemd
├── test/                        # Integration test assets (e.g. svdrpstub)
├── scripts/                     # Helper scripts
├── docs/                        # Documentation (see docs/ARCHITECTURE.md)
├── screenshots/                 # UI screenshots
├── build/                       # Local build output (make build)
├── dist/                        # GoReleaser output (local)
├── go.mod
├── go.sum
├── Makefile
└── README.md
```

## Technology Stack

- **Language**: Go 1.26+
- **Web**: Go 1.22+ internal router
- **Templates**: html/template
- **Config**: YAML with validation
- **Logging**: slog (stdlib)
- **Frontend**: htmx + modern CSS
- **Themes**: Embedded Chroma UI catalog with optional local theme overrides

## Requirements

### Core requirements (always)

- A running **VDR** instance you can reach from where `vdradmin-go` runs.
- **SVDRP access** to that VDR (host/port and credentials depending on your setup).
- Basic network connectivity between `vdradmin-go` and VDR.
- Some features require that `vdradmin-go` runs on the same host as VDR.
- `config.yaml` needs to be writeable by the user `vdradmin-go` process uses (e.g. `vdr`) if you make changes via the UI.

### Build from source ("make run" / "make build")

Shared themes and components come from
[Chroma UI](https://github.com/githubixx/chroma-ui). This checkout pins the
published release `v0.6.0`, which embeds 51 themes, and
serves bundled theme fonts locally.
Normal builds fetch that exact version;
no sibling checkout or local workspace is required.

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
See [the theme guide](docs/THEMES.md) for complete local overrides.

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

### Release readiness and post-review handoff

Local workspace checks are not evidence of a portable release. The
non-publishing preflight is:

```sh
sh scripts/check-release-readiness.sh
```

It always disables workspaces, requires a versioned Chroma UI dependency
without a replacement, checks `go mod tidy -diff`, and verifies module
integrity. It never edits dependency manifests or publishes anything.
The current dependency is pinned to the published Chroma UI release `v0.6.0`.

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

### Using the released binary

- No build toolchain needed.

### Docker / docker-compose

- Docker Engine.
- For `docker compose`, install the Docker Compose plugin.
- Ensure the container can reach your VDR (networking/hostnames/firewalls).

Arch Linux:

```bash
sudo pacman -Syu
sudo pacman -S --needed docker docker-compose
```

### systemd service

- A Linux system with `systemd`.
- A suitable place for the binary and config file, and correct permissions for the service user.

### Feature-specific requirements (optional)

- **Play or archive recordings** (`/recordings`): requires `ffmpeg` on the `vdradmin-go` host. `ffprobe` enables lower-CPU playback when streams can be copied and measures archive progress. The Docker image includes both.
- **Watch TV snapshots** (`/watch`): requires a VDR setup where the SVDRP `GRAB` command works (often not available on headless/recording-only setups).
- **Watch TV streaming** (HLS proxy mode): requires a stream source (commonly `vdr-plugin-streamdev-server`) and `ffmpeg` on the `vdradmin-go` host.
- **EPGSearch-related pages/features**: typically require the VDR `epgsearch` plugin (package names vary by distro).

Arch Linux:

```bash
sudo pacman -S --needed ffmpeg
yay -S vdr-streamdev-server vdr-epgsearch
```

## Quick Start

```bash
# Build
make run
```

Open URL `http://127.0.0.1:8080` in your browser. Use default username `admin` and password `admin`. Some actions in the UI will cause creating a `config.yaml` in the current directory to store the state.

## Usage / Deployment Options

`vdradmin-go` can be run in multiple ways depending on your setup.

Releases are built via GitHub Actions (GoReleaser) when a semantic version tag is pushed (e.g. `0.1.0` or `0.1.0-rc.1`).

### 1) Use the released binary

- Download the `linux_amd64` archive from the latest [GitHub Release](https://github.com/githubixx/vdradmin-go/releases). E.g.:

```bash
export VDRADMIN_GO_VERSION="0.3.0"

wget https://github.com/githubixx/vdradmin-go/releases/download/${VDRADMIN_GO_VERSION}/vdradmin-go_${VDRADMIN_GO_VERSION}_linux_amd64.tar.gz
```

- Extract it

```bash
tar xvfz vdradmin-go_${VDRADMIN_GO_VERSION}_linux_amd64.tar.gz
```

- Run it with default settings:

```bash
./vdradmin-go
```

- Or with a configuration file

```bash
./vdradmin-go --config /path/to/config.yaml
```

The release archive also contains `vdradmin-go-mcp`. See [docs/MCP.md](docs/MCP.md) for local stdio use, Streamable HTTP, systemd, and client integrations.

### 2) Use the Docker container (GHCR)

- Check for latest version in [Github Container Registry (GHCR)](https://github.com/githubixx/vdradmin-go/releases)

- Pull the image from GitHub Container Registry:

```bash
export VDRADMIN_GO_VERSION="0.3.0"

docker pull ghcr.io/githubixx/vdradmin-go:${VDRADMIN_GO_VERSION}
```

- Run the container:

```bash
docker run \
  --rm -p 8080:8080 \
  -v "${PWD}/config.yaml:/app/config.yaml" \
  ghcr.io/githubixx/vdradmin-go:${VDRADMIN_GO_VERSION}
```

- Run the container (also mount your VDR recordings directory):

Make sure `vdr.video_dir` in your `config.yaml` matches the container path (example below uses `/var/lib/video.00`).

```bash
docker run \
  --rm -p 8080:8080 \
  -v "${PWD}/config.yaml:/app/config.yaml" \
  -v "/var/lib/video.00:/var/lib/video.00" \
  ghcr.io/githubixx/vdradmin-go:${VDRADMIN_GO_VERSION}
```

### 3) Run as a systemd service

If you want vdradmin-go to start automatically on boot:

1. Install the `vdradmin-go` binary together with its `web/` asset directory, or use the Arch package.
2. Copy `deployments/systemd/vdradmin-go.service` to your systemd directory and adjust the asset/config paths for a manual installation.
3. Ensure the service account has VDR recording-directory and archive-target permissions.
4. Enable and start:

```bash
sudo systemctl daemon-reload
sudo systemctl enable --now vdradmin-go
```

### Arch Linux package

The source package definition lives in `packaging/arch/`. It builds a tagged
release into `/usr/bin/vdradmin-go`, installs web assets in
`/usr/share/vdradmin-go/web`, and provides `vdradmin-go.service`.

The service runs as `vdr:vdr` so it has the same recording-directory ownership
model as VDR. Archive destination directories must also be writable by `vdr`.
See `packaging/arch/README.md` for local package builds and AUR release steps.

### MCP systemd service

For a systemd-managed MCP HTTP endpoint, install `deployments/systemd/vdradmin-go-mcp.service` and enable `vdradmin-go-mcp`. It is unauthenticated and binds to `127.0.0.1:8081` by default; see [docs/MCP.md](docs/MCP.md) before changing that listener.

### 4) Use docker-compose

There is an example compose file at `deployments/docker-compose.yml`.
Typically you will:

- set the image to `ghcr.io/githubixx/vdradmin-go:${VDRADMIN_GO_VERSION}` (check for latest version in [Github Container Registry (GHCR)](https://github.com/githubixx/vdradmin-go/releases))
- mount your `config.yaml` into the container

Then run:

```bash
docker compose -f deployments/docker-compose.yml up -d
```

## Configuration

See `configs/config.example.yaml` for full configuration options.

## MCP

`vdradmin-go-mcp` offers read-only EPG search, schedule browsing, current programmes, recording search, and timer listing to MCP clients. It reuses the configured VDR connection and wanted-channel filtering. Direct execution uses stdio; the optional HTTP listener is intended for local systemd use and is loopback-only by default. See [docs/MCP.md](docs/MCP.md) for setup in VS Code, Claude Code, and Codex.

## Themes

vdradmin-go includes a modular theme system for easy customization:

### Built-in themes

- **System** (default): Automatically follows OS/browser dark/light mode preference
- **Light**: Always use light theme
- **Dark**: Always use dark theme
- **Curated bundled themes**: `aurora-glass-1`, `cartoon-1`, `crt-starfield-1`, `fitness`, `glas-1`, `gold-1`, `golden-moon`, `leather-style-black-1`, `leather-style-red-1`, `lighting-1`, `luxury-1`, `mantle-1`, `metal-1`, `retro-arcade`, `solar-system-1`, `space-night-1`, `spaceship-2`
- **Spaceship variants**: `spaceship-blue-(dark|light)`, `spaceship-cyan-(dark|light)`, `spaceship-green-(dark|light)`, `spaceship-grey-(dark|light)`, `spaceship-magenta-(dark|light)`, `spaceship-mono-(dark|light)`, `spaceship-orange-(dark|light)`, `spaceship-purple-(dark|light)`, `spaceship-red-(dark|light)`, `spaceship-yellow-(dark|light)`

All 51 themes are embedded by Chroma UI. Optional subdirectories under
`web/themes/` add complete custom themes or replace embedded IDs. Each must
contain valid `theme.yaml` and nonempty `theme.css`. The Configurations page
shows `System (auto)` plus the merged catalog.

### Custom themes

Create custom themes by copying an existing theme directory:

```bash
# Copy a complete theme from your Chroma UI checkout
CHROMA_UI_DIR=/path/to/chroma-ui
mkdir -p web/themes
cp -r "$CHROMA_UI_DIR/assets/themes/light" web/themes/mytheme
sed -i 's/data-theme="light"/data-theme="mytheme"/g' web/themes/mytheme/theme.css

# Edit colors in theme.css (40 CSS variables)
nano web/themes/mytheme/theme.css

# Update metadata
nano web/themes/mytheme/theme.yaml
```

Custom themes are discovered automatically at startup and appear in **Configurations** → **Theme** after restart.
If you only edit an existing theme's `theme.css`, a browser reload is usually enough because theme CSS is served with `Cache-Control: no-cache`.
If you add a new theme directory, rename a theme, or change `theme.yaml`, restart vdradmin-go so the available theme list is rebuilt.

For complete documentation on creating custom themes, including:

- CSS variable reference
- Color customization examples
- Troubleshooting guide

See `docs/THEMES.md`.

## Sort recordings by episodes

On the **Recordings** page, choose an **Episodes** order under **Sort by**.
Only folders with at least two sibling `.rec` directories appear. Order them by
episode count (most first), name (A–Z or Z–A), or the date of the first episode
(newest or oldest first). Search shows matching episodes without changing the
folder's total count or first-episode date.

## Play recordings in the browser

Admins can select **Play** on an individual recording, including in an episode
group. The app reads the recording's `.ts` files from `vdr.video_dir` and
prepares a temporary HLS stream with FFmpeg (H.264 video and AAC audio when
present). The originals are not modified, and no archive is created. The
feature supports completed TV and radio recordings, not recordings still in
progress. Radio playback uses `ffprobe` to identify audio-only recordings and
FFmpeg to stream temporary AAC HLS segments through the browser's audio
controls, without waiting to convert the whole recording.

When `ffprobe` finds compatible progressive H.264 and suitable keyframes
in the sampled portion of each source file, playback copies the video rather
than re-encoding it, preserving the original quality and bitrate. It also
copies compatible AAC audio, otherwise it converts just the audio.
If probing is unavailable or the video cannot be
copied safely, FFmpeg encodes video and audio, deinterlacing only when needed.
This fallback reads at up to 1.5× real time and limits video and filter
threads to reduce CPU load. For video and radio recordings, **Recording position**
shows the full timeline when the source durations can be determined.
Jumping outside the prepared range starts a new stream near the selected
time. H.264 stream copy may start slightly before or after the selected time
at a nearby keyframe. Expect a short buffer wait, not a wait for the skipped
portion to be processed.

Playback can start before all segments are ready. The video controls can seek
within the current stream as it grows. If autoplay is blocked, use the video
controls. The player uses hls.js where supported and falls back to native HLS. **Back to
recordings** stops an unfinished encode immediately if no other viewer is
using it. Browser navigation also attempts to release the viewer; if that
request is lost, an unfinished encode with no active viewers stops after
two minutes without playback requests.

The server allows two simultaneous encodes and retains up to eight jobs.
It checks the combined temporary output against an 8 GiB budget each second
(not a filesystem quota), evicting old output or stopping an encode if needed.
Completed output expires after 15 minutes without requests; all jobs expire
after six hours from creation.
Use a temporary filesystem with sufficient free space. On graceful shutdown,
the server stops encodes and removes their temporary files.

## Archive recordings

The **Recordings** page (`/recordings`) includes an **Archive** action (admin-only) that remuxes a VDR recording directory (multiple `*.ts` segments) into a single `video.(mkv|mp4)` inside `archive.base_dir`.

Requirements:

- `ffmpeg` installed on the `vdradmin-go` host
- Optional: `ffprobe` measures recording duration for percentage progress and
  an estimated time remaining. The job page refreshes every two seconds and
  shows a themed sweep while progress cannot yet be measured.

Configuration:

- `archive.base_dir`: absolute output directory root
- `archive.profiles`: optional list of destination profiles (movie/series) so you can add more archive directories or customize defaults
- `archive.ffmpeg_profiles`: named ffmpeg argument profiles; exactly one is the default, and another can be selected for an individual archive job

Safety defaults:

- keeps originals
- runs in background
- refuses to overwrite an existing output file

## Watch TV

The **Watch TV** page (`/watch`) provides:

- a periodically refreshed **snapshot** (configurable interval + size)
- a **remote control** (SVDRP `HITK`)
- a **channel list** restricted to channels configured in **Configurations** (wanted channels)

### Snapshot requirements

The snapshot feature uses the SVDRP `GRAB` command.

- If your VDR does not support `GRAB` (or cannot grab a picture on the VDR host), the page will still load but snapshots will fail. This is common for headless/recording-only VDR instances that have tuners but no primary video output/decoder device.

For troubleshooting and background, see `docs/WATCHTV.md`.

### Optional: stream URL mode (headless setups)

If you run VDR headless (recording-only) and `GRAB` cannot work, you can enable streaming for `/watch`.

#### Recommended: HLS proxy (built-in transcoding)

Configure `vdr.streamdev_backend_url` in Configurations:

- Example: `http://127.0.0.1:3000/{channel}`
- Requires: `ffmpeg` installed on the `vdradmin-go` host
- Requires: Suitable plugin like `vdr-plugin-streamdev-server`
- `vdradmin-go` will transcode streamdev MPEG-TS to browser-playable HLS automatically
- `/watch` uses internal proxy endpoint `/watch/stream/{channel}/index.m3u8`

#### Alternative: Direct external stream URL

- Configure `vdr.stream_url_template` if you have a pre-existing HLS/MJPEG/WebM endpoint
- The template may contain `{channel}`, which will be replaced with the selected VDR channel **number** (e.g. `1`, `2`, `3`).
- `/watch` embeds the URL into an HTML5 `<video>` element. The URL must point to a format your browser can play (for example HLS `.m3u8` or a browser-supported MP4/WebM stream).

If you use `vdr-plugin-streamdev-server`, its HTTP server commonly runs on port `3000` and can serve channels by number, e.g. `http://127.0.0.1:3000/1`.

Note: streamdev’s default outputs are typically TS/PES/ES, which most browsers do not play directly; you may need an external remux/transcode step to get true in-browser playback.

## Testing

vdradmin-go has a comprehensive test suite covering multiple testing strategies:

### Running Tests

```bash
# Run all tests (unit + race detection)
make test

# Run tests with coverage report
make test-coverage

# Run integration tests (requires Docker)
go test -tags=integration ./internal/integration -v

# Compare UI screenshots and run browser interactions (requires Docker)
CHROMA_UI_DIR= bash scripts/test-e2e.sh

# Run fuzz tests (optional, time-intensive)
go test -fuzz=FuzzParseSVDRPResponse -fuzztime=5m ./internal/adapters/secondary/svdrp/
```

The browser runner uses the pinned Chroma dependency by default. For coordinated
changes with a local Chroma checkout, explicitly set
`CHROMA_UI_DIR=/path/to/chroma-ui` instead; see the
[browser test guide](test/e2e/README.md).

### Test Coverage

- **250+ tests** across 7 packages
- **Unit tests**: Domain models, services, handlers, SVDRP protocol
- **Integration tests**: Real SVDRP protocol communication with testcontainers
- **Property-based tests**: Domain invariants using `testing/quick`
- **Fuzz tests**: SVDRP protocol parsing with Go 1.18+ fuzzing
- **Race detection**: Concurrent access validation (automatically enabled by `make test`)
- **Port contract tests**: VDRClient interface compliance validation
- **Browser regression tests**: Playwright theme screenshots and Chromium/Firefox
  interactions against isolated fixtures; see [the browser test guide](test/e2e/README.md)

### Test Architecture

The test suite follows the same hexagonal architecture as the application:

- **Domain tests** (`internal/domain/*_test.go`): Model validation, business rules, property-based testing
- **Port contract tests** (`internal/ports/vdr_contract_test.go`): Reusable test suite ensuring all VDRClient implementations behave consistently
- **Service tests** (`internal/application/services/*_test.go`): Use case orchestration with canonical mocks
- **Adapter tests** (`internal/adapters/**/*_test.go`): HTTP handlers, SVDRP protocol parsing, fuzz testing
- **Integration tests** (`internal/integration/svdrp_integration_test.go`): Full protocol validation with Docker containers
- **Race tests** (`internal/application/services/race_test.go`): Concurrency safety validation

### Integration Tests (Docker)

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

Recent coverage (via `make test-coverage`):

- HTTP handlers: ~36%
- SVDRP adapter: ~57%
- Archive service: ~31%
- Application services: ~47%
- Port interfaces: ~79%
- Config infrastructure: ~32%

Note: Coverage percentages reflect tested code paths. Low percentages often indicate error handling paths that require specific VDR states to trigger.

## License

[GNU General Public License v3.0 or later](https://spdx.org/licenses/GPL-3.0-or-later.html)
