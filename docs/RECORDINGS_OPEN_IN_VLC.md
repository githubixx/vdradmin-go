# Open archived recordings in VLC/mpv (Firefox + KDE)

Once an [archive job](RECORDINGS.md#archive-recordings) finishes, open its
output using **Copy URL** with either player, or set up **Open in VLC** on
Firefox and KDE Plasma 6.x.

For MP4 output, most browsers can play it inline.

For MKV output, browsers often **can’t** play it inline and will typically **download** the file instead. That’s expected.

Inline playback depends on codec support. Browsers cannot reliably launch
a local player from an HTTP link. Instead, the Archive Job page provides a
direct network URL with HTTP Range support via `http.ServeFile`.

## Recommended usage (works without any KDE setup)

1. On the Archive Job page, click **Copy URL**.
2. VLC: `Media → Open Network Stream…` and paste the URL.
3. mpv: run `mpv "<PASTED_URL>"`.

This works for both MKV and MP4 output.

## Optional: enable Open in VLC (Firefox + KDE)

The **Open in VLC** button uses the `vlc:` protocol. Register a handler
for `x-scheme-handler/vlc` on the desktop running Firefox. There is no
dedicated mpv button; use **Copy URL** for mpv.

### 1) Create handler script

Create `~/.local/bin/vlc-url-handler`:

```sh
#!/bin/sh
raw="$1"
raw="${raw#vlc:}"
url="$(python3 -c 'import sys,urllib.parse; print(urllib.parse.unquote(sys.argv[1]))' "$raw")"
exec vlc "$url"
```

Make it executable:

```sh
chmod +x ~/.local/bin/vlc-url-handler
```

Why URL-decoding?

Firefox/KDE can mangle nested URLs if you try `vlc://http://...`. The UI therefore emits links like:

- `vlc:<urlencoded-http-url>`

The handler script decodes that back into a normal `http(s)://...` URL before launching VLC.

### 2) Create `.desktop` files

Create `~/.local/share/applications/vlc-url-handler.desktop`:

```ini
[Desktop Entry]
Type=Application
Name=VLC URL Handler
Exec=/home/<YOUR_USER>/.local/bin/vlc-url-handler %u
NoDisplay=true
Terminal=false
MimeType=x-scheme-handler/vlc;
```

Important:

- KDE’s `kbuildsycoca6` will ignore desktop entries without `Type=Application`.
- Replace `/home/<YOUR_USER>/...` with your real path.

Rebuild KDE service cache:

```sh
kbuildsycoca6
```

### 3) Register defaults via `xdg-mime`

KDE 6.x may not expose “URL Handler” in System Settings as a separate page. Using `xdg-mime` works reliably:

```sh
xdg-mime default vlc-url-handler.desktop x-scheme-handler/vlc
```

Verify:

```sh
xdg-mime query default x-scheme-handler/vlc
```

### 4) Firefox prompt

After this, clicking **Open in VLC** should cause Firefox to prompt to open an external application.

If you don’t see a prompt, restart Firefox once after `kbuildsycoca6`.

## VLC keeps asking for credentials

If VLC prompts for Basic Auth credentials every time you open a new recording, it’s usually because:

- Each archive job uses a different output URL (different job id), and VLC doesn’t reliably persist Basic Auth credentials per host/realm the way browsers do.
- Players do not inherit the browser's authentication. A remote player
  needs its own access to the archive URL.

For playback on the server itself, use a direct loopback URL matching the
listener. Both IPv4 (`127.0.0.1`) and IPv6 (`::1`) loopback are trusted
without adding CIDRs. Do not trust an entire LAN just to suppress prompts:
`auth.local_nets` grants [administrator access](SECURITY.md#web-access-and-password-storage),
not just playback access.
