# vdradmin-go Architecture

## Overview

vdradmin-go follows **Hexagonal Architecture** (Ports & Adapters): the domain and application logic stay independent of transport (HTTP) and integration details (SVDRP). This keeps use cases easy to maintain and test, and adapters easy to swap.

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

## Project background

`vdradmin-go` is a web frontend for [VDR](https://tvdr.de/) written in Go using hexagonal architecture, clean code practices, and modern web technologies. It's inspired by [vdradmin-am](http://andreas.vdr-developer.org/vdradmin-am/index.html) but most probably wont implement every feature of `vdradmin-am`. This is really a very opinionated implementation of a VDR web frontend that mainly satisfies my needs ;-)

I use `vdradmin-go` daily. Despite the [test suite](DEVELOPMENT.md#testing),
including race detection, fuzzing and integration tests, some features are
still alpha or beta quality and others may not work at all. Expect bugs,
especially when changing files or deleting recordings.

This code was mainly generated with Claude Code (initial conversion of `vdradmin-am` Perl code to Go) and GPT-5.2 (everything else). Originally, I just wanted to see how far I can get converting the Perl code base of `vdradmin-am` (~7500 lines of code) to Go and more recent technologies. But it turned out it worked very well and got a useable application at the end.

## Goals

- **Modern Architecture**: Hexagonal (ports & adapters) architecture for maintainability
- **Clean Code**: Following Go best practices and SOLID principles
- **Modern UI**: [htmx](https://htmx.org/) for dynamic interactions, modern CSS, minimal JavaScript
- **Customizable**: Modular theme system with built-in light/dark themes and support for custom themes
- **Type Safety**: Strong typing with comprehensive error handling
- **Performance**: Concurrent operations, efficient caching
- **Security**: Secure authentication, input validation, HTTPS support
- **Observability**: Structured logging, metrics, tracing ready

## Architecture Layers

```plain
Browser                                  MCP client
   │ HTTP                                   │ stdio or Streamable HTTP
   ▼                                        ▼
vdradmin-go (web adapter)                vdradmin-go-mcp (read-only adapter)
   ├── Archive and playback jobs → Files, FFmpeg and ffprobe
   ├── Live HLS proxy → Stream source and FFmpeg
   │                                        │
   └───────────────┐       ┌────────────────┘
                   ▼       ▼
             Application services → Domain models and rules
                       │
                ports.VDRClient
                       │
                 SVDRP client → VDR
```

Each executable creates its own services, in-memory caches and VDR connection.
Both use `EPGService`, `TimerService` and `RecordingService`. The web
application also uses `AutoTimerService`. The domain defines `Channel`,
`EPGEvent`, `Timer`, `Recording` and `AutoTimer` along with validation rules.
See [MCP tools](MCP.md), [recording jobs](RECORDINGS.md) and
[live streaming](WATCHTV.md#hls-proxy-recommended) for the user-facing behavior.

## Directory Structure

```plain
vdradmin-go/
├── cmd/
│   ├── vdradmin-go/           # Web application entry point (main.go)
│   └── vdradmin-go-mcp/       # MCP entry point
├── internal/
│   ├── domain/                # Domain layer (core business logic)
│   │   ├── models.go          # Domain entities
│   │   └── errors.go          # Domain errors
│   ├── ports/                 # Interfaces (hexagonal ports)
│   │   └── vdr.go             # VDR client interface
│   ├── application/           # Application layer (use cases)
│   │   ├── archive/           # Recording archive jobs
│   │   ├── playback/          # Temporary HLS jobs, probing and seeking
│   │   └── services/
│   │       ├── epg_service.go
│   │       ├── timer_service.go
│   │       ├── recording_service.go
│   │       └── autotimer_service.go
│   ├── adapters/              # Implementations (hexagonal adapters)
│   │   ├── primary/           # Incoming adapters
│   │   │   ├── mcp/
│   │   │   └── http/          # HTTP server, handlers, middleware, HLS proxy
│   │   │       ├── handlers.go
│   │   │       ├── middleware.go
│   │   │       ├── hls_proxy.go
│   │   │       ├── recording_playback.go
│   │   │       └── server.go
│   │   └── secondary/         # Outgoing adapters
│   │       └── svdrp/
│   │           └── client.go  # SVDRP protocol implementation
│   ├── integration/           # Docker-backed protocol tests
│   └── infrastructure/        # Cross-cutting concerns
│       ├── config/            # Configuration loading and validation
│       │   └── config.go
│       └── theme/             # Adapter around the Chroma UI catalog
├── web/
│   ├── templates/             # HTML templates
│   ├── themes/                # Optional complete local theme overrides
│   └── static/                # VDR layouts, compatibility CSS, and application assets
│       ├── css/
│       ├── js/
│       └── img/
├── configs/                   # Example configuration files
├── deployments/               # Docker, systemd
├── docs/                      # Documentation
├── test/                      # Integration test assets (e.g. svdrpstub)
├── scripts/                   # Helper scripts
├── screenshots/               # UI screenshots
├── build/                     # Local build output (make build)
├── dist/                      # Local GoReleaser output
├── go.mod
├── go.sum
├── Makefile
└── README.md
```

## Key Design Principles

### 1. Dependency Inversion

Dependencies flow inward toward the domain:

- **Adapters** depend on **Ports** (interfaces)
- **Domain** has no dependencies
- **Application Services** depend on **Domain** and **Ports**

### 2. Separation of Concerns

Each layer has a single responsibility:

- **Domain**: Business entities and rules
- **Application**: Use cases and orchestration
- **Adapters**: External communication
- **Infrastructure**: Technical concerns

### 3. Testability

The `VDRClient` interface enables:

- Easy mocking in unit tests
- Test doubles for integration tests
- Isolated testing of each layer

### 4. Flexibility

Examples of possible changes, not currently shipped alternatives:

- Replace HTTP with gRPC
- Replace SVDRP with REST API
- Replace in-memory cache with Redis

### 5. MCP Primary Adapter

`vdradmin-go-mcp` is a second primary adapter beside the web interface. Its `search_epg` tool converts typed MCP input into `services.EPGSearchCriteria`, then calls `EPGService`. The service owns validation, VDR access, wanted-channel filtering, matching, sorting, and result bounds; the MCP adapter only translates protocol values and formats structured output. The binary supports client-owned stdio and stateless Streamable HTTP for the loopback systemd service.

## Data Flow

### Example: Creating a Timer from EPG

1. The HTTP handler reads the event ID and optional channel ID from the POST.
2. It calls `EPGService.GetEPG` and finds the matching event. The service
   can use cached data or fetch it through `VDRClient`.
3. The handler passes the event, priority, lifetime and recording margins
   to `TimerService.CreateTimerFromEPG`.
4. The timer service constructs a `domain.Timer`, validates it and calls
   `VDRClient.CreateTimer`. The SVDRP adapter sends the request to VDR.
5. The handler translates the result into an HTTP response.

## Technology Choices

### Core

- **Go 1.26+**: Latest features, enhanced routing
- **net/http**: Standard library routing (Go 1.22+ enhancements)
- **html/template**: Standard library templating
- **slog**: Standard library structured logging

### Frontend

- **htmx**: Dynamic UI without JavaScript frameworks
- **Modern CSS**: Grid, Flexbox, CSS Variables
- **Minimal JavaScript**: htmx plus optional Chroma UI theme, menu, and select helpers served from `/ui/js/`

### Shared UI boundary

[Chroma UI](https://github.com/githubixx/chroma-ui) is a pinned Go module, not
a separate service or runtime asset download. Its catalog embeds all 55 themes,
runtime artwork, fonts, shared component CSS, navigation templates, and optional
JavaScript helpers. The infrastructure theme adapter delegates discovery,
validation, reload, and asset serving to that catalog.

VDR owns navigation contents, authorization, routes, configured theme selection,
page templates, domain layouts, and recording/tuner presentation. Styles load
in this order: Chroma foundation, VDR layout, selected theme, VDR compatibility.
Compatibility rules for bundled themes are gated by catalog-assigned source
metadata rather than merely matching a theme ID.

The filesystem still supplies VDR templates and application static assets.
An optional theme directory provides complete replacements or additional themes;
replacement assets never fall back to a bundled theme. Ordinary builds fetch
the module revision pinned in `go.mod`; external workspaces are optional for
coordinated development, not a requirement for deployment. See the
[theme guide](THEMES.md) and [browser test guide](../test/e2e/README.md).

### Theme routes and compatibility

Shared assets use `/ui/css/`, `/ui/js/`, and `/ui/fonts/`. Theme stylesheets
served under `/themes/` load bundled fonts from `/fonts/`. The existing
`/themes/<id>/theme.css` route remains available with revalidation, and relative
theme artwork resolves under `/themes/<id>/assets/`. Legacy
`/static/img/themes/<id>/...` URLs remain supported; application-local files
take precedence on those legacy URLs. Theme routes retain application
middleware; local static assets retain their existing serving policy.

Stylesheet ordering is shared foundation, VDR layout, selected theme, then
VDR compatibility rules. Existing domain class names remain available alongside
generic component hooks for custom themes. Built-in-theme-specific compatibility
rules apply only when `data-theme-source="bundled"` is rendered; complete local
replacements with the same ID retain control of their theme styling.

For Tactile Cyan 1 and Glas 3, VDR keeps the background fixed to the viewport
and uses smaller corners on the Wanted Channels lists so the rows remain readable.
Burger-menu links in every bundled theme disable common ligatures so fonts
such as Share Tech Mono render both letters in `Configurations`. Custom
themes retain control of their menu typography.

Generic items follow Chroma UI's
[item state color contract](https://github.com/githubixx/chroma-ui/blob/v0.8.0/README.md#item-state-color-contract):
active borders are green, warnings yellow/orange, and errors red. Default
items use an ordinary theme border, not the active-state accent. These meanings
also apply to SVG frames. VDR-specific recording/tuner treatments remain in
the application compatibility layer rather than redefining generic statuses.
For bundled Metal 1, timer collisions use orange borders and critical conflicts
use red, including their timeline blocks. Its neutral button palette and
recording treatment remain separate from these problem indicators.

Archive jobs use Chroma UI's themed progress fill for both percentages and
the unknown-duration sweep. With reduced motion enabled, the sweep is shown
as a stationary segment.
Desktop programme lists reserve a consistent font-relative width for time
ranges, so titles and subtitles align across cards and channel groups.
Mobile stacking and Information-popup date layouts are unchanged.

Playing Today's TV Guide reuses the themed channel headings, `ui-item` programme
cards, enhanced selects and buttons. Its channel pager uses Chroma UI's
`ui-pager` composition; channel ranges, selection and navigation remain
application-owned. Guide-only layout rules stack time,
programme content and actions within each card, and responsive channel paging
keeps the grid within the available width without nested scrolling. Compact
guide-only card padding, row gaps and slot separation reduce the minimum heights
that drive the global timeline. Full titles and subtitle paragraphs remain
visible in guide cards; subtitles use compact margins and line spacing without
clipping or line clamping. List View and Information keep their existing layout.
Programme positions and heights follow the same clipped time window in every channel.
Shared chronological boundary positions are measured from all channels,
including off-page ones. Each card imposes its own minimum readable height;
quiet intervals are compressed instead of letting a short clipped programme
set the scale for the whole day. Heights are therefore adaptive, not strictly
proportional to duration, and paging does not change boundary positions. Channel
headings share a measured height; themed gaps preserve times with missing data.
Overlapping EPG entries use parallel lanes within their channel.
The filter toolbar stays above the pager so
open dropdowns remain clickable, including in themes with stacked glass panels.
Bundled Spaceship 2 retains its shared responsive header wrapping on the guide;
the existing List View and other pages keep their compatibility layout.

### Configuration

- **YAML**: Human-readable configuration
- **Validation**: Built-in config validation

### Deployment

- **Docker**: Containerization
- **systemd**: Native Linux service

## Testing Strategy

Domain tests run without VDR. Service tests substitute a mock `VDRClient`,
while integration tests exercise the SVDRP adapter against a containerized
stub. HTTP tests use `httptest` to check form parsing, responses and error
handling. Browser tests cover rendered layouts and interactions.

See [Development](DEVELOPMENT.md#testing) for commands, test locations,
port contract examples and Docker requirements.

### Test Coverage Philosophy

**What We Test:**

- Domain logic and business rules (high coverage)
- Port interface contracts (ensures consistency)
- Protocol parsing (fuzz testing for robustness)
- Concurrent access patterns (race detection)
- Critical user flows (integration tests)

**What We Don't Over-Test:**

- Simple getters/setters
- Framework code (Go stdlib, third-party libraries)
- Unreachable error paths

See [coverage metrics](DEVELOPMENT.md#coverage-metrics) for historical
figures and their limitations.

## Security

### Authentication

- HTTP Basic Auth with configurable administrator and guest accounts
- [Trusted loopback and configured networks](SECURITY.md#web-access-and-password-storage)
- [Separate MCP listener](SECURITY.md#mcp-http-listener) without web authentication

### Authorization

- Role-based access control
- Admin/guest roles
- Middleware enforcement

### Security Headers

- X-Content-Type-Options
- X-Frame-Options
- X-XSS-Protection
- Referrer-Policy

### Input Validation

- Form validation
- Domain-level validation
- SQL injection prevention (no SQL used)
- XSS prevention (template auto-escaping)

## Performance

### Caching

- EPG cache (configurable expiry)
- Recording cache (configurable expiry)
- In-memory caching with TTL

### Concurrency

- Goroutines for concurrent requests
- Each SVDRP client serializes commands on a single connection with a mutex.
  Concurrent HTTP requests can wait for that connection.

### Compression

- gzip middleware for clients that accept it, except on media routes that
  serve byte ranges without compression
- Reduced bandwidth usage

## Observability

### Logging

- Structured logging with slog
- Request/response logging
- Error logging with context

### Metrics (Future)

- Prometheus metrics
- Request duration
- Error rates
- Cache hit rates

### Tracing (Future)

- OpenTelemetry integration
- Distributed tracing

## Extensibility

### Adding New Features

1. **Define Domain Model** in `internal/domain/`
2. **Create Port** in `internal/ports/` if needed
3. **Implement Service** in `internal/application/services/`
4. **Create HTTP Handler** in `internal/adapters/primary/http/`
5. **Add Routes** in `server.go`
6. **Create Templates** in `web/templates/`

### Example: Adding Channel Management

```go
// 1. Domain
type ChannelGroup struct {
    ID       int
    Name     string
    Channels []string
}

// 2. Port (if needed)
type ChannelManager interface {
    GetGroups(ctx context.Context) ([]ChannelGroup, error)
}

// 3. Service
type ChannelService struct {
    vdrClient ports.VDRClient
}

// 4. Handler
func (h *Handler) ChannelGroups(w http.ResponseWriter, r *http.Request) {
    // Implementation
}

// 5. Route
mux.Handle("GET /channel-groups", chain(handler.ChannelGroups, commonMiddleware...))
```

## Best Practices

1. **Keep domain pure**: No external dependencies in domain layer
2. **Use interfaces**: Define ports as interfaces
3. **Validate early**: Validate at service layer
4. **Handle errors**: Wrap errors with context
5. **Log appropriately**: Info for operations, Error for failures
6. **Test thoroughly**: Unit tests for logic, integration for adapters
7. **Document decisions**: Update architecture docs for major changes

## Feature Status and Future Enhancements

- [ ] WebSocket support for real-time updates
- [ ] GraphQL API as alternative to REST
- [ ] Prometheus metrics export
- [ ] OpenTelemetry tracing
- [ ] Multi-VDR support
- [x] [Browser streaming for completed recordings](RECORDINGS.md#play-recordings-in-the-browser)
- [ ] Mobile-responsive UI improvements
- [ ] PWA (Progressive Web App) support
