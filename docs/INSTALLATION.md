# Installation and configuration

Check the [requirements](#requirements) and [configuration](#configuration),
then choose an installation method:

- [Released binary](#released-binary)
- [Docker](#docker)
- [Docker Compose](#docker-compose)
- [systemd service](#systemd-service)
- [Arch Linux package](#arch-linux-package)
- [Build from source](DEVELOPMENT.md#build-from-source)

For the optional read-only MCP server, see [MCP systemd service](#mcp-systemd-service).

## Requirements

### Core requirements (always)

- A running **VDR** instance you can reach from where `vdradmin-go` runs.
- **SVDRP access** to that VDR. Allow connections from the host running
  vdradmin-go in VDR's SVDRP host configuration.

### Feature-specific requirements (optional)

- **[Play or archive recordings](RECORDINGS.md)** (`/recordings`): run on the
  VDR host or mount the recording files at the paths VDR reports. Set
  `vdr.video_dir` accordingly. Install `ffmpeg` and, for radio playback,
  lower-CPU stream copying and archive progress, `ffprobe`. Docker includes
  both. Check the [archive profile requirements](RECORDINGS.md#choose-an-ffmpeg-profile)
  before using the example VAAPI profile.
- **[Watch TV snapshots](WATCHTV.md#snapshot-prerequisites-svdrp-grab)**:
  VDR must support the SVDRP `GRAB` command. Headless or recording-only
  setups often lack a video output device that can capture snapshots.
- **[Watch TV streaming](WATCHTV.md#hls-proxy-recommended)**: the built-in
  HLS proxy needs `ffmpeg` on the vdradmin-go host and a stream source
  such as the VDR `streamdev-server` plugin.
- **EPGSearch**: install the `epgsearch` plugin on VDR for search timers.
  Ordinary programme searches do not require it.

#### Optional package installation examples

Run only the commands for the features you need. Install `ffmpeg` (which
includes `ffprobe`) where vdradmin-go runs and the plugins where VDR runs.
If you use the vdradmin-go Docker image, skip the FFmpeg installation.

#### Ubuntu 24.04 LTS, Ubuntu 26.04 LTS and Debian 13

The package names are the same on all three releases. On Ubuntu, make sure
the **Universe** repository is enabled. Run `sudo apt update` on each host
before installing packages.

```bash
# vdradmin-go host: recording playback, archiving and HLS streaming
sudo apt install ffmpeg

# VDR host: live TV streaming
sudo apt install vdr-plugin-streamdev-server

# VDR host: search timers
sudo apt install vdr-plugin-epgsearch
```

#### Arch Linux

FFmpeg is available from the official repositories. The VDR plugins are
available from the AUR; these examples use `yay`.

```bash
# vdradmin-go host: recording playback, archiving and HLS streaming
sudo pacman -S --needed ffmpeg

# VDR host: live TV streaming
yay -S vdr-streamdev-server

# VDR host: search timers
yay -S vdr-epgsearch
```

## Configuration

Start with the [local quick start](../README.md#quick-start) and use
[the example configuration](../configs/config.example.yaml) as a reference.
Set `vdr.host` and `vdr.port` to your VDR's SVDRP address (defaults:
`localhost` and `6419`; older installations may use `2001`).

By default, the server looks for `config.yaml` in its working directory.
Some UI actions create this file to persist state, so the process needs
permission to create or update it. To run outside the extracted directory,
point `--assets-dir` at the supplied `web/` directory.

**Before starting the server:** without configuration the web interface
listens on `0.0.0.0:8080` and accepts `admin` / `admin`. The example file
instead uses `admin` / `changeme` and bypasses authentication for addresses
listed in `auth.local_nets`. Set your own `auth.admin_pass` and keep
`server.host` on `127.0.0.1` for local use.

With authentication enabled, direct loopback connections always get
administrator access without a prompt. `auth.local_nets: []` removes only
additional trusted networks. Protect remote access with TLS and review
[web access and password storage](SECURITY.md#web-access-and-password-storage)
before exposing the service through a reverse proxy.

## Released binary

No build toolchain is needed. Download the `linux_amd64` archive from
[GitHub Releases](https://github.com/githubixx/vdradmin-go/releases).
Replace the example version `0.8.0` with the release you want.

```bash
export VDRADMIN_GO_VERSION="0.8.0"

wget https://github.com/githubixx/vdradmin-go/releases/download/${VDRADMIN_GO_VERSION}/vdradmin-go_${VDRADMIN_GO_VERSION}_linux_amd64.tar.gz
```

Extract it in a new directory:

```bash
tar xvfz vdradmin-go_${VDRADMIN_GO_VERSION}_linux_amd64.tar.gz
```

After [configuring the server](#configuration), run it from that directory:

```bash
./vdradmin-go
```

Or specify another configuration file:

```bash
./vdradmin-go --config /path/to/config.yaml
```

The release archive also contains `vdradmin-go-mcp`. See [docs/MCP.md](MCP.md) for local stdio use, Streamable HTTP, systemd, and client integrations.

## Docker

- Docker Engine.
- For `docker compose`, install the Docker Compose plugin.
- Ensure the container can reach your VDR (networking/hostnames/firewalls).

Arch Linux:

```bash
sudo pacman -Syu
sudo pacman -S --needed docker docker-compose
```

Pull the image from GitHub Container Registry (GHCR). Replace the example tag `0.8.0` with your chosen [release](https://github.com/githubixx/vdradmin-go/releases):

```bash
export VDRADMIN_GO_VERSION="0.8.0"

docker pull ghcr.io/githubixx/vdradmin-go:${VDRADMIN_GO_VERSION}
```

Create `config.yaml` before mounting it. Inside the container, set
`server.host` to `0.0.0.0` and choose a `vdr.host` reachable from Docker.
The examples publish port 8080 on all host interfaces; for local access only,
replace `-p 8080:8080` with `-p 127.0.0.1:8080:8080`.

```bash
docker run \
  --rm -p 8080:8080 \
  -v "${PWD}/config.yaml:/app/config.yaml" \
  ghcr.io/githubixx/vdradmin-go:${VDRADMIN_GO_VERSION}
```

To also mount your VDR recordings directory:

Make sure `vdr.video_dir` in your `config.yaml` matches the container path (example below uses `/var/lib/video.00`).

```bash
docker run \
  --rm -p 8080:8080 \
  -v "${PWD}/config.yaml:/app/config.yaml" \
  -v "/var/lib/video.00:/var/lib/video.00" \
  ghcr.io/githubixx/vdradmin-go:${VDRADMIN_GO_VERSION}
```

### Docker Compose

The [example Compose file](../deployments/docker-compose.yml) builds from the
repository checkout. Before starting it:

- Create `deployments/config.yaml`. Compose resolves `./config.yaml` relative
  to the Compose file, not the shell's current directory. Use the container
  settings described under [Docker](#docker).
- The `:ro` mount prevents **Save** from persisting UI changes. To allow
  saves, remove `:ro` from the configuration mount and grant the container
  user (UID 1000 in the supplied image) write access to the file.
- The named volume at `/recordings` is read-only and does not automatically
  contain host recordings. For a host VDR, replace it with a bind mount at
  the path VDR reports and set `vdr.video_dir` to match. Mount a separate
  writable destination for archives.
- For local access only, change `8080:8080` to `127.0.0.1:8080:8080`.
- To use a [published image](#docker) instead, replace the service's `build:`
  block with `image: ghcr.io/githubixx/vdradmin-go:${VDRADMIN_GO_VERSION}`
  and export the chosen release version.

Run from the repository root:

```bash
docker compose -f deployments/docker-compose.yml up -d
```

## systemd service

- A Linux system with `systemd`.
- A suitable place for the binary and config file, and correct permissions for the service user.

If you want vdradmin-go to start automatically on boot:

1. Install the `vdradmin-go` binary together with its `web/` asset directory, or use the Arch package.
2. Copy [vdradmin-go.service](../deployments/systemd/vdradmin-go.service) to your systemd directory and adjust the asset/config paths for a manual installation.
3. Ensure the service account has VDR recording-directory and archive-target permissions.
4. Enable and start:

```bash
sudo systemctl daemon-reload
sudo systemctl enable --now vdradmin-go
```

## Arch Linux package

The source package definition lives in `packaging/arch/`. It builds a tagged
release into `/usr/bin/vdradmin-go`, installs web assets in
`/usr/share/vdradmin-go/web`, and provides `vdradmin-go.service`.

The service runs as `vdr:vdr` so it has the same recording-directory ownership
model as VDR. Archive destination directories must also be writable by `vdr`.
See the [Arch packaging guide](../packaging/arch/README.md) for local package builds and AUR release steps.

## MCP systemd service

For a systemd-managed MCP HTTP endpoint, [install and enable the MCP service](MCP.md#systemd).
It is unauthenticated and binds to `127.0.0.1:8081` by default;
read the [HTTP access precautions](MCP.md#streamable-http) before changing that listener.
