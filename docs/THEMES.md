# Themes in vdradmin-go

vdradmin-go ships with the themes, artwork and fonts embedded in
[Chroma UI v0.8.0](https://github.com/githubixx/chroma-ui/tree/v0.8.0).
You don't need a separate theme directory or a connection to Google Fonts.

## Choose a theme

As an administrator, open **Configurations → General Settings → Default theme**.
Select a theme and click **Apply** to try it or **Save** to keep it after
a restart. This setting is the application default, not a browser preference.

- **System (auto)** follows your browser's light or dark preference. This is the default.
- **Light** and **Dark** keep the same appearance regardless of your system settings.
- Other entries show the display names of bundled and locally installed themes.

Browse the [vdradmin-go screenshots](../GALLERY.md) or the
[Chroma UI gallery](https://github.com/githubixx/chroma-ui/blob/v0.8.0/GALLERY.md).

### Configure by ID

When editing `config.yaml` directly, use the **ID**, not the display name.
Find it in the [bundled theme catalog](https://github.com/githubixx/chroma-ui/blob/v0.8.0/README.md#bundled-themes)
or use the directory name of a local theme. For example:

```yaml
ui:
  theme: "luxury-1"
```

Restart vdradmin-go after editing the file. Set `theme: system` to return
to automatic selection. An unknown ID prevents startup.

## Install a local theme

Place the complete theme directory under `themes/` inside the directory
specified by `--assets-dir` (default: `web/`). For example, a theme with
the ID `blue` would have these files:

```text
web/themes/blue/
├── theme.yaml
├── theme.css
└── assets/       (only if the theme uses artwork)
```

1. Check the [Chroma UI override requirements](https://github.com/githubixx/chroma-ui/blob/v0.8.0/README.md#local-theme-overrides).
   To adapt an existing theme, copy its entire directory from the
   [versioned theme sources](https://github.com/githubixx/chroma-ui/tree/v0.8.0/assets/themes).
   For a new ID, change the CSS `data-theme` selectors to match the directory
   name and give the theme a distinct display name in `theme.yaml`.
2. Make sure the account running vdradmin-go can read the theme files.
3. Restart vdradmin-go, then select the theme in **Configurations**.

**Using an existing ID replaces the entire bundled theme**, including its
artwork. Missing files do not fall back to bundled copies. Older installations
may still contain theme directories that hide bundled updates. Back them up
outside the active assets directory and restore only intentional overrides.

## Troubleshooting

- **Startup fails:** Check the logs for the offending path or ID. A malformed
  local theme can prevent startup even when another theme is selected.
  Check the directory name, metadata and nonempty stylesheet. Before removing
  a custom-only theme, switch to `system` or another available ID.
- **Theme missing from the list:** Check the running service's `--assets-dir`.
  Restart after adding, removing or renaming a theme or changing `theme.yaml`.
- **CSS changes not visible:** Reload the page. Local stylesheets are served
  with `Cache-Control: no-cache`. If needed, hard-refresh (`Ctrl+F5`), check
  the browser console for CSS errors and compare variables with a working theme.

For technical details, see [how to verify the active theme source](DEVELOPMENT.md#verifying-chroma-ui-is-in-use)
and [how vdradmin-go applies compatibility styles](ARCHITECTURE.md#theme-routes-and-compatibility).
