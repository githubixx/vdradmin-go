# UI regression tests

These tests preserve the reviewed vdradmin-go appearance after Chroma UI
integration, using baselines established before extraction plus explicitly
approved visual fixes. They use real HTTP handlers, templates, CSS, and JavaScript with an
isolated Go fixture server. They do not connect to a real VDR or modify your
configuration or recordings.

## Reproducible comparison

Install Docker, then run from the repository root:

```sh
CHROMA_UI_DIR= bash scripts/test-e2e.sh
```

The default fixture builder uses the Chroma revision pinned in `go.mod`, not a
local checkout. It and UI CI first run the non-publishing standalone dependency
preflight with workspaces disabled. The current pin is the published Chroma UI
tag `v0.8.0`; a separate Chroma checkout is not required.

For coordinated local changes, optionally run:

```sh
CHROMA_UI_DIR=/path/to/chroma-ui bash scripts/test-e2e.sh
```

This explicitly supplies Chroma as a Docker named build context. The fixture
builder creates a container-local workspace; no sibling path or local
replacement is committed. A successful workspace run does not substitute for
verifying the pinned dependency through the standalone builder.

The runner builds an isolated fixture server and uses the pinned Playwright
1.64.1 Ubuntu amd64 image, including its pinned browser binaries and system fonts.
Chromium uses **exact pixel comparisons**, with the exceptions documented
below; Firefox runs
behavior tests. Do not generate authoritative screenshots on the host OS:
font rendering can differ.

Chromium uses software rendering (`--disable-gpu`) to reduce compositing
variance. Two reviewed exceptions permit at most 100 differing pixels each in
`aurora-glass-1-mobile-timers.png` and `luxury-1-mobile-timers.png`. Repeated
captures showed 52-97 and 25-52 changing backdrop-filter edge pixels,
respectively, around translucent buttons. The limit is roughly 0.012% of the
Aurora image. Color thresholds remain zero, and dimension changes still fail.
The leather themes' raster frame edges can also vary during software rendering.
Repeated captures showed up to 83 differing pixels in the affected channel
screenshots and 882 in black mobile timers; black desktop timers differed by
661 pixels. CI run 42468600632 differed by 137 and 196 pixels in black and red
desktop channels, respectively, and by 1,108 pixels in red mobile timers. The
corresponding limits are 200 for black desktop channels, 250 for red desktop
channels, 100 each for black and red mobile channels, 700 for black desktop
timers, 1,000 for black mobile timers, and 1,400 for red mobile timers. The CI
differences are confined to panel edges and at most two RGB levels per channel;
color thresholds remain zero.

CI run 42481407296 showed 762 differing pixels along red desktop timer frame
edges, with at most two RGB levels per channel. That image permits 950 pixels
at zero color threshold and independently checks the recording, collision and
conflict border colors.

The same CI run differed by 1,911 pixels in `mantle-1-mobile-timers.png`,
primarily in the day selector shadow, with smaller differences at the menu icon
and timeline edge. Its limit is 2,300 pixels at zero color threshold. The test
also verifies the date selector and menu icon's key styles, timer state border
colors, and the presence of the critical timeline block.

Three further exceptions were approved after inspecting the actual GitHub CI
images and repeating the affected cases four times locally:

- `spaceship-grey-dark-desktop-watch.png` and
  `spaceship-grey-light-desktop-watch.png`: at most 12 differing pixels each.
  CI differed in 9 and 10 pixels, respectively, by only one RGB level at the
  rounded Size selector edge.
- `crt-starfield-1-mobile-configurations.png`: at most 3,600 differing pixels
  (about 0.18% of its 390×5272 image). CI reported 3,561 differences in faint
  gradients and the rasterized inset-shadow edge on the FFmpeg profile button.
  Text, page dimensions and surrounding layout were unchanged. This case also
  asserts the button's single-line height, action-row alignment and containment.

Those five exceptions retain a zero color threshold.

A sixth exception, `spaceship-grey-light-mobile-recordings.png`, uses a
perceptual color threshold of `0.02` and at most 450 differing pixels. The actual
GitHub image differed in 9,107 pixels at zero threshold, mostly one-level RGB
changes in soft shadows/blur regions; at `0.02`, 419 pixels differ. This
image-specific threshold is one tenth of Playwright's default `0.2`; it is not
a percentage of pixels. The case independently verifies all three cards'
Delete/Archive labels, visibility, alignment and containment.

A seventh user-approved exception permits at most 40 differing pixels at zero
color threshold in `light-mobile-playing-guide.png`. After the hourly toolbar
change, repeated captures differed by 13–39 pixels at the rounded Record-button
edge; geometry and contents were unchanged. This case independently checks the
Record button's label, visibility, enabled state, purple background, white text
and rounded corners, in addition to the guide's existing containment assertions.

The first six exceptions retain their original reference images; the seventh
uses the reviewed hourly-toolbar guide reference.

An eighth user-approved exception, `spaceship-blue-light-mobile-channels.png`,
uses threshold `0.02` and at most 1,050 differing pixels. The exact image from
CI run 40092427470 differs by 7,851 pixels at zero threshold and 1,020 at `0.02`,
concentrated in Information-button glow and a few burger-menu pixels. Its
original reference is retained. Independent assertions check all three
Information links, text/border/glow colors, rounded corners, action alignment
and containment, plus the burger icon's line dimensions and colors.

CI run 42481407296 exposed three additional small control-edge differences:

- `dark-mobile-playing-guide.png`: consecutive captures differed by 25-58
  pixels around the Record button. The limit is 70 pixels; the case also
  checks the button's label, enabled state, colors and rounded corners.
- `retro-arcade-mobile-channels.png`: 11 pixels differed at the channel and day
  selector edges. The limit is 20 pixels; both selected labels must be visible.
- `spaceship-blue-light-desktop-watch.png`: consecutive captures alternated by
  9 pixels at the Size selector edge, with the final image matching the
  baseline. The limit is 15 pixels; Watch layout and the selected, rounded
  Size control are checked separately.

These three retain zero color threshold and their existing baselines.

Dimension changes still fail.
Every other screenshot retains zero color threshold and zero
differing pixels. Do not broaden these exceptions to accommodate application
changes. Local passes alone do not prove identical rendering on another CI
host; review failed CI images before attributing differences to rendering noise.

The v0.5.0 upgrade refreshed references for the Matrix 1 dropdown entry and
the rendering changes from Chroma's bundled font files. The existing
per-image tolerances did not change.

The inventory check covers all 55 themes. Hacker 1, RSI Megademo 1, Winter 1,
Matrix 1, the ten themes added in Chroma UI v0.4.1, and the two Raumpatrouille
themes added in v0.8.0 have Channels smoke tests in both browsers. These themes
also check how `Configurations` renders
in the burger menu after fonts load, to catch broken ligatures in new themes.
Checks for Hacker 1, RSI Megademo 1, and Winter 1 verify
their bundled artwork loads, and the Matrix 1 check verifies a successful
same-origin font request. The reference browser
matrix covers the 19 original non-HUD themes, including `spaceship-2`, plus
`spaceship-blue-light` as the representative for the 20 color variants.
These 20 themes cover channels and timers at desktop and mobile widths.
Selected themes additionally cover
recordings, configuration, the Watch TV shell, and event details. The focused
grey-light mobile recordings and grey dark/light desktop Watch checks remain
separate; the cyan HUD guide regressions also remain. This reduces repeated
layout and screenshot coverage, but does not visually verify every HUD palette.
The recording playback checks create pairs of MPEG-TS sources with MPEG-2 or
H.264 video. They start playback through the Recordings UI, read a ranged HLS
segment, and verify decoded frames before and after forward and backward seeks.
Interaction tests cover menus, theme options,
htmx refresh, explicit theme selection, mobile navigation, and native controls.
The hourly-filter reload check awaits the shared font/image readiness helper
before reloading and again afterward to avoid cancelling font requests.
Firefox can cancel Golden Orbit's and Matrix 1's field artwork when native
selects are enhanced; the smoke tests require the replacement image requests
to finish successfully.
An abort without a successful replacement in the same page still fails the test.
The suite also covers both OS color schemes in system mode.
Programme-column alignment checks exercise the 20 matrix themes on Channels and
Playing at 1440px, 769px, and 390px in Chromium and Firefox, including varied
time digits and long-title wrapping. Metal-specific checks verify orange
collisions and red critical conflicts on timer cards and timeline blocks while
retaining metallic buttons and recording styling. A Chromium/Firefox check
verifies Aurora's centered navigation badge/menu and aligned archive-job actions.

### Playing Today TV Guide

Guide tests opt into `/__test/guide` after resetting the isolated fixture server.
The `many` scenario provides nine channels with different programme counts and
durations, a long title/subtitle, clipped programmes, internal/leading gaps, a
channel without EPG data, and an inactive scheduled timer. `empty` supplies an
empty schedule; `overlap` adds overlapping programme entries. `morning` includes
a 05:30–09:00 programme and an off-page programme clipped to one minute in a
07:00–24:00 window. `dense` provides long subtitles and two off-page five-minute
programmes before 09:10, while the first three channels each have one programme
ending at 09:10. The `showcase` scenario supplies sample listings for
`/now?h=18`, Channels and the Winter 1 TV Guide in the [README tour](../../README.md#see-vdradmin-go-in-action).
It uses the fixture date for the guide and channels, and the server's current
day for What's on. None of these scenarios changes the default reference pages.

Chromium and Firefox cover layout selection, channel paging and boundaries,
keyboard channel selection, history/reload/resize, day/time state preservation
(including navigation through an empty day), Information popups, real timer
creation, viewer permissions, invalid view input, unknown anchors and the
JavaScript-disabled fallback. Geometry checks cover all 20 matrix themes at 1440px,
769px and 390px, including the last channel page. They assert no horizontal
document overflow, one row of channel columns, stacked programme content/actions
and contained controls, including the shared Chroma UI `ui-pager` layout.
They also verify equal timeline endpoints, matching
time boundaries, chronological ordering, full window coverage, and no vertical
card overflow. Explicit cases cover two/three/one programmes within the same
hour, one-minute clipped slots, stable scale across channel pages, and overlapping
entries with separately accessible actions. Go tests cover boundary exclusions,
gap generation, retained original programme times, overlap lanes, 24:00,
daylight-saving midnight boundaries and correction of reversed/equal times.
Hourly dropdown checks verify automatic end advancement, retention of later
ends, disabled-option styling and keyboard skipping in both views. The 20 matrix
themes also assert equal toolbar control heights, typography, vertical padding
and rounded corners at desktop/intermediate/mobile widths.
A full-day compactness regression checks
Metal and Spaceship Cyan Dark at desktop/mobile widths: the morning programme's
visible slot must be at most 700px tall, and the entire guide at most 2500px,
despite the off-page one-minute slot. It also checks that 09:00 retains its
position across channel pages. The dense-schedule regression limits the first
programme row to 400px including full subtitles at desktop/mobile widths in
those same two themes and verifies that the 09:10 boundary and total timeline height remain unchanged
when paging. It also checks full title and inline subtitle visibility, while
Information and List View retain their existing subtitle paragraphs.
System mode exercises both OS color schemes.

Representative themes have new desktop/mobile guide references, including the
open view dropdown. These are additional baselines, not replacements for the
existing reference pages; all existing comparison thresholds remain unchanged.
The guide includes 100 browser behavior checks and 16 visual cases with 32
images, bringing the complete suite to 311 tests and 248 reference images.
The hourly-filter change refreshes only those 32 guide references. Apart from
the specifically approved Light mobile guide exception above, comparison
thresholds and the other reference images are unchanged.
The subsequent run 40092427470 CI follow-up adds only the approved Blue Light
mobile Channels policy described above; it changes no reference images.
Generate only these new references with:

```sh
CHROMA_UI_DIR= bash scripts/test-e2e.sh --project=chromium \
  --grep 'TV Guide reference' --update-snapshots
CHROMA_UI_DIR= bash scripts/test-e2e.sh
```

Reports, actual/expected/diff images, and failure traces are written to ignored
`test-results/` and `playwright-report/` directories. CI runs comparisons, never
automatic snapshot updates.

## Known pre-existing layout issues

The `*-mobile-channels.png` baselines retain an existing responsive-layout bug:
the Channel label/dropdown and Day label/date dropdown do not fit within the
mobile viewport. Preserve these expectations until a separately approved fix;
this is a deferred application bug, not an accepted new regression or a reason
to regenerate the baselines. Fix it separately later.

Some `*-mobile-timers.png` baselines also retain a theme-specific layout bug:
the 0-24 hour timeline below the date dropdown does not fit within the mobile
viewport. The user confirmed that `crt-starfield-1-mobile-timers.png` renders
the timeline correctly; the full set of affected themes has not been checked.
Leave the layout and expectations unchanged in unrelated work and address
affected themes separately later.

## Intentional baseline changes

Only after reviewing a deliberate visual change:

```sh
# Replace the selector with the exact approved set of tests.
bash scripts/test-e2e.sh --project=chromium --grep 'approved test selector' --update-snapshots
bash scripts/test-e2e.sh
bash scripts/test-e2e.sh
```

Review the changed PNG files before accepting them. A migration failure is not
permission to replace the original expectations.

The original 216 reference images retained their appearance except for these
explicitly approved updates. Some are now retained for historical reference
rather than exercised by the reduced HUD matrix:

- `chromium/behavior.spec.js/metal-theme-dropdown-open.png`: opaque Metal
  dropdown, readable selected text, and scrolling the current selection into
  view. Changes were confined to the dropdown rectangle.
- `chromium/themes.spec.js/metal-1-{desktop,mobile}-timers.png`: orange collision
  and red critical-conflict indicators on timer cards and timeline blocks.
- All 37 `chromium/themes.spec.js/*-desktop-channels.png` images, the two
  `system-{light,dark}-channels.png` images, and
  `chromium/behavior.spec.js/metal-menu-open.png`: consistent desktop time-column
  widths so programme titles align. Mobile stacking and Information popups
  remain unchanged.
- `chromium/themes.spec.js/aurora-glass-1-{desktop,mobile}-{channels,timers}.png`:
  the later navigation-centering fix changes the desktop header height and
  mobile menu-button placement. These references retain that fix rather than
  reverting it to match the earlier screenshots.

The last alignment update changed exactly 40 images and preserved the other
176 reference hashes, including the earlier approved Metal fixes. The complete
193-test run passed afterward. These approvals do not authorize broad snapshot
regeneration for future changes.

## Local debugging

Node.js 22 or newer and Go matching the main module are needed for host runs:

```sh
npm ci
npm run test:e2e:resources
npx playwright install chromium firefox
npm run test:e2e -- --project=firefox
```

The fixture process is owned by Playwright and is stopped when the run ends.
Port 18763 must be free; the runner refuses to reuse an existing server.

## External resources

Chroma UI bundles theme fonts, so browser tests load them directly from the
fixture server instead of Google Fonts. The only locked external resources
are htmx and Watch TV's hls.js. Browser tests fulfill those requests from a
test-only cache verified against SHA-256 hashes in `resources.lock.json`.

`npm run test:e2e:resources` downloads missing cached resources and rejects
any hash mismatch. To intentionally update the resource lock, first download
the pinned Chroma module with
`GOWORK=off go mod download github.com/githubixx/chroma-ui`, then run
`npm run test:e2e:resources:update`, review URL/hash changes, and review the
resulting screenshot differences. Discovery includes the pinned Chroma shared
and theme stylesheets plus VDR templates/styles and any local overrides.
If an external stylesheet is added, keep its reviewed CSS fixture in
`test/e2e/resources/` alongside the lock update. A cold cache requires network
access during setup; screenshot rendering does not depend on live external responses.

Run `npm run test:e2e:resources:test` for the offline resource-bootstrap
regressions. The Docker build also runs them before preparing its cold cache.

Do not silently substitute system fonts or a fake htmx implementation.

## Dynamic content normalization

The server uses fixed EPG/recording data, an all-day recording timer, and
tomorrow-relative overlaps/conflicts. Tests read the timer URL from readiness
metadata so the timeline remains populated on later dates. Restart the fixture
if a run crosses its reported startup-day midnight expiry.

Only screenshot captures normalize timer calendar text, the footer year, and
random temporary storage prefixes in configuration inputs/profile cells.
Markup, links, time-of-day labels, state indicators, panel styling, and actions
are preserved. Normalized configuration values are never submitted.

The Watch TV fixture supplies a deterministic image and current programme
through the real application handlers. Screenshots wait for those responses,
fonts, and images rather than capturing a transient loading state. Real video
streaming, transcoding, and archive execution are outside this visual suite.

Watch TV captures use snapshot mode, so its toolbar differs from streaming
mode. Both share the screen/remote/channel layout. Before capturing, geometry
assertions verify three separate, equal-height desktop panels (stacked on
mobile), containment of every remote button, no Watch TV panel/grid overflow,
and programme information below the panels. Behavior tests exercise every
snapshot size on desktop and mobile and the CRT Starfield remote at 1280×720.
The original oversized-screen expectations were corrected after a reference
image exposed snapshot sizing that covered the neighboring panels.
Spaceship 2's desktop-only column and margin overrides are also restricted
to the desktop breakpoint so its mobile panels stack correctly.
