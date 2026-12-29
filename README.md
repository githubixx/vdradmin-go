# vdradmin-go

vdradmin-go is a web interface for [VDR](https://tvdr.de/). Browse the
programme guide, schedule recordings and manage your recording library
from a browser.

## Quick links

- **[Quick start](#quick-start)** — Download, configure and run vdradmin-go.
- **[Documentation](#documentation)** — Find installation, configuration and
  feature guides.
- **[Theme gallery](GALLERY.md)** — Explore available themes and screenshots.

## Features

- See what's on now, search upcoming programmes and manage timers.
- Browse recordings by episode, play completed TV and radio recordings
  or archive them as MKV or MP4 files.
- Control VDR remotely, view snapshots or watch live TV.

Playback, archiving and live TV have
[additional requirements](docs/INSTALLATION.md#feature-specific-requirements-optional).

**Before you use it:** Some features are still experimental. Take particular
care with actions that change files, especially deleting recordings.

## See vdradmin-go in action

<!-- markdownlint-disable MD033 -->
<picture>
  <source media="(prefers-reduced-motion: reduce)"
          srcset="screenshots/vdradmin-go_channels_01.png">
  <img src="screenshots/showcase.webp"
       alt="30-second tour: browse programmes, switch channels, scroll the
            Winter 1 TV Guide, zoom the timer timeline, group episodes and
            use the TV remote.">
</picture>
<!-- markdownlint-enable MD033 -->

[Watch the full-resolution video (MP4, 30 seconds)](screenshots/showcase.mp4)
or [browse theme screenshots](GALLERY.md). The tour uses sample listings
and a TV test pattern rather than a live broadcast.

## Quick start

This example runs the released **Linux x86-64 (amd64)** binary on the same
machine as VDR. You need a running VDR that accepts SVDRP connections.
No Go installation is required.

### 1. Download and extract

Download the `linux_amd64.tar.gz` archive from the
[latest release](https://github.com/githubixx/vdradmin-go/releases/latest).
Save it in an empty directory and run the following there:

```sh
tar -xzf vdradmin-go_*_linux_amd64.tar.gz
```

Keep the extracted `web/` directory alongside the executable.

### 2. Connect to VDR

Create `config.yaml` in the same directory. **Replace the password**
before starting. This example limits web access to the local machine.
If VDR runs elsewhere, change `vdr.host` and `vdr.port` to its SVDRP address.

```yaml
server:
  host: "127.0.0.1"
vdr:
  host: "localhost"
  port: 6419
auth:
  admin_user: "admin"
  admin_pass: "replace-with-your-own-password"
```

Keep the file writable by the account running vdradmin-go so it can save
settings. See [configuration](docs/INSTALLATION.md#configuration) before
allowing network access.

### 3. Start and check the connection

```sh
./vdradmin-go
```

Open <http://127.0.0.1:8080> and select **Channels** to check that your VDR
channel list appears. Direct loopback connections get administrator access
without a password prompt. For connections that require authentication,
sign in as `admin` with the password you set.

Other ways to run vdradmin-go:

- [Docker](docs/INSTALLATION.md#docker)
- [Docker Compose](docs/INSTALLATION.md#docker-compose)
- [systemd](docs/INSTALLATION.md#systemd-service)
- [Arch Linux](docs/INSTALLATION.md#arch-linux-package)
- [Build from source](docs/DEVELOPMENT.md#build-from-source)

## Documentation

### Install and configure

- [Installation options](docs/INSTALLATION.md)
- [Configuration](docs/INSTALLATION.md#configuration)
- [Example settings](configs/config.example.yaml)

### Watch and record

- [Live TV and snapshots](docs/WATCHTV.md)
- [Sort, play and archive recordings](docs/RECORDINGS.md)
- [Open archives in VLC or mpv](docs/RECORDINGS_OPEN_IN_VLC.md)

### Customize and integrate

- [Theme gallery](GALLERY.md)
- [Choose a theme or install a local override](docs/THEMES.md)
- [Connect an MCP client for read-only access](docs/MCP.md)

### Build and contribute

- [Development and releases](docs/DEVELOPMENT.md)
- [Browser tests](test/e2e/README.md)
- [Arch packaging](packaging/arch/README.md)
- [Architecture and project background](docs/ARCHITECTURE.md)
- [Security](docs/SECURITY.md)

## License

[GNU General Public License v3.0 or later](https://spdx.org/licenses/GPL-3.0-or-later.html)
