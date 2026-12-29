import { test, expect, themes, newThemes, matrixThemes, enhancedSelectFields, selectTheme, openPage, waitForPageResources, screenshot, routeResources, assertWatchLayout, guideURL, prepareGuide, choosePlayingOption, assertGuideLayout } from './fixtures.js';

test.beforeEach(async ({ request }) => {
  await selectTheme(request, 'metal-1');
});

test('menu preserves navigation, active link, Escape focus and outside click', async ({ page }) => {
  await openPage(page, '/channels?day=2026-10-17');
  const menu = page.getByLabel('Menu', { exact: true });
  await menu.focus();
  await page.keyboard.press('Enter');
  await expect(page.getByRole('link', { name: 'Channels', exact: true })).toHaveAttribute('aria-current', 'page');
  await expect(page.getByRole('link', { name: 'Jobs', exact: true })).toBeVisible();
  await expect(page.getByRole('link', { name: 'Recordings', exact: true })).toHaveAttribute('href', '/recordings');
  if (test.info().project.name === 'chromium') await screenshot(page, 'metal-menu-open');
  await page.keyboard.press('Escape');
  await expect(page.getByRole('link', { name: 'Jobs', exact: true })).not.toBeVisible();
  await expect(menu).toBeFocused();
  await menu.click();
  await page.locator('main').click({ position: { x: 5, y: 5 } });
  await expect(page.getByRole('link', { name: 'Jobs', exact: true })).not.toBeVisible();
});

for (const theme of ['spaceship-2', ...newThemes]) {
  test(`Configurations menu label renders separate letters in ${theme}`, async ({ page, request }) => {
    await selectTheme(request, theme);
    await openPage(page, '/channels?day=2026-10-17');
    await page.getByLabel('Menu', { exact: true }).click();
    const link = page.getByRole('link', { name: 'Configurations', exact: true });
    await expect(link).toBeVisible();
    await waitForPageResources(page);
    const widths = await link.evaluate(element => {
      const range = document.createRange();
      range.selectNodeContents(element);
      const actual = range.getBoundingClientRect().width;
      element.style.fontVariantLigatures = 'no-common-ligatures';
      return { actual, unligated: range.getBoundingClientRect().width };
    });
    expect(widths.actual).toBeCloseTo(widths.unligated, 1);
  });
}

test('Aurora Glass aligns shared navigation and archive-job actions', async ({ page, request }) => {
  await selectTheme(request, 'aurora-glass-1');
  await openPage(page, '/recordings/archive/jobs');
  const layout = await page.evaluate(() => {
    const badge = document.querySelector('.nav-user .badge').getBoundingClientRect();
    const menu = document.querySelector('.nav-burger-button').getBoundingClientRect();
    const grid = document.createElement('div');
    grid.className = 'config-grid';
    grid.innerHTML = '<label>Actions</label><div class="archive-job-actions"><a class="btn btn-sm btn-secondary">Jobs</a><button class="btn btn-sm btn-danger">Cancel</button></div>';
    document.querySelector('main').append(grid);
    const [jobs, cancel] = grid.querySelectorAll('.archive-job-actions > *');
    return {
      navigationCenterDifference: Math.abs((badge.top + badge.bottom) - (menu.top + menu.bottom)),
      actionTopDifference: Math.abs(jobs.getBoundingClientRect().top - cancel.getBoundingClientRect().top),
    };
  });
  expect(layout.navigationCenterDifference, 'Admin badge and burger menu should be vertically centered').toBeLessThanOrEqual(1);
  expect(layout.actionTopDifference, 'Jobs and Cancel should share a top edge').toBeLessThanOrEqual(1);
});

for (const [theme, background] of [
  ['matrix-1', /control-primary\.webp/],
  ['spaceship-blue-light', /linear-gradient\(90deg, rgba\(96, 165, 250, 0\.8\)/],
]) {
  test(`Archive progress stays visible and updates the ETA in ${theme}`, async ({ page, request }) => {
    await selectTheme(request, theme);
    await page.clock.pauseAt(new Date('2026-10-17T12:01:00Z'));
    await page.emulateMedia({ reducedMotion: 'no-preference' });
    const samples = [
      { status: 'running', percent: 0 },
      { status: 'running', percent: 0.001 },
      { status: 'running', percent: 25, eta: '30s' },
      { status: 'running', percent: 50, eta: '20s' },
      { status: 'success', percent: 100 },
    ];
    let polls = 0;
    await page.route('**/recordings/archive/job/poll?*', route => {
      const { status, percent, eta } = samples[Math.min(polls++, samples.length - 1)];
      return route.fulfill({ json: { status, progress: { known_duration: true, percent, eta } } });
    });

    await openPage(page, '/__test/archive-job');
    const sweep = page.locator('#progress-indeterminate');
    const fill = sweep.locator('.progress-bar');
    const percentage = page.locator('#progress-bar');
    const meta = page.locator('#progress-meta');
    await expect(meta).toContainText('Measuring progress');
    await expect(fill).toBeVisible();
    await expect(percentage).toBeHidden();
    await expect(fill).toHaveCSS('background-image', background);
    await expect(sweep).toHaveCSS('animation-name', 'progress-sweep');
    if (theme === 'spaceship-blue-light') await expect(fill).toHaveCSS('animation-name', 'progress-scan');

    await page.emulateMedia({ reducedMotion: 'reduce' });
    await expect(sweep).toHaveCSS('animation-name', 'none');
    await expect(fill).toHaveCSS('animation-name', 'none');
    await expect(fill).toBeVisible();
    await page.clock.runFor(1999);
    expect(polls).toBe(1);
    await page.clock.runFor(1);
    await expect(percentage).toBeVisible();
    await expect(percentage).toHaveCSS('width', '2px');
    await expect(percentage).toHaveCSS('background-image', background);
    await expect(sweep).toBeHidden();
    await expect(meta).not.toContainText('Estimated time remaining');

    await page.clock.runFor(2000);
    await expect(meta).toContainText('Estimated time remaining: 30s');
    await page.clock.runFor(2000);
    await expect(meta).toContainText('Estimated time remaining: 20s');
    await page.clock.runFor(2000);
    await expect(page.locator('#job-state')).toHaveText('success');
    await expect(meta).toContainText('100.0%');
    await expect(meta).not.toContainText('Estimated time remaining');
    await expect(sweep).toBeHidden();
  });
}

test('Aurora Glass uses updated shared glass on VDR cards', async ({ page, request }) => {
  await selectTheme(request, 'aurora-glass-1');
  await openPage(page, '/channels?day=2026-10-17');
  const card = page.locator('.epg-item').first();
  await expect(card).toHaveCSS('background-color', 'rgba(7, 15, 50, 0.55)');
  await expect(card).toHaveCSS('backdrop-filter', 'blur(18px) saturate(1.35)');
  const gloss = await card.evaluate(element => getComputedStyle(element, '::before').backgroundImage);
  expect(gloss).toContain('radial-gradient');
  expect(gloss).not.toContain('panel-gloss.svg');
  await openPage(page, '/configurations');
  await expect(page.locator('.config-panel').first()).toHaveCSS('background-color', 'rgba(7, 15, 50, 0.55)');
});

for (const theme of ['leather-style-black-1', 'leather-style-red-1']) {
  test(`${theme} channel headings have readable contrast`, async ({ page, request }) => {
    await selectTheme(request, theme);
    const readiness = await request.get('/__test/ready');
    expect(readiness.ok()).toBeTruthy();
    const { urls } = await readiness.json();
    for (const url of [urls.channels, urls.playing]) {
      await openPage(page, url);
      const ratio = await page.locator('.channels-day').first().evaluate(element => {
        const style = getComputedStyle(element);
        const luminance = color => {
          const channels = color.match(/\d+/g).slice(0, 3).map(Number);
          const linear = channels.map(value => {
            const channel = value / 255;
            return channel <= 0.04045 ? channel / 12.92 : ((channel + 0.055) / 1.055) ** 2.4;
          });
          return 0.2126 * linear[0] + 0.7152 * linear[1] + 0.0722 * linear[2];
        };
        const foreground = luminance(style.color);
        const background = luminance(style.backgroundColor);
        return (Math.max(foreground, background) + 0.05) / (Math.min(foreground, background) + 0.05);
      });
      expect(ratio).toBeGreaterThanOrEqual(4.5);
    }
  });
}

test('explicit theme wins over browser preference and legacy cookie', async ({ page, context }) => {
  await context.addCookies([{ name: 'theme', value: 'light', url: 'http://127.0.0.1:18763' }]);
  await page.emulateMedia({ colorScheme: 'dark' });
  await openPage(page, '/channels?day=2026-10-17');
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'metal-1');
  await page.emulateMedia({ colorScheme: 'light' });
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'metal-1');
});

test('theme options and enhanced selects are available', async ({ page }) => {
  await openPage(page, '/configurations');
  const themeSelect = page.locator('select[name="ui_theme"]');
  const options = await themeSelect.locator('option').evaluateAll(options => options.map(option => option.value).sort());
  expect(options).toEqual(['system', ...themes].sort());
  await expect(themeSelect.locator('option[value="hacker-1"]')).toHaveText('Hacker 1');
  await expect(themeSelect.locator('option[value="rsi-megademo-1"]')).toHaveText('RSI Megademo 1');
  await expect(themeSelect.locator('option[value="leather-style-black-1"]')).toHaveText('Leather Style Black 1');
  await expect(themeSelect.locator('option[value="leather-style-red-1"]')).toHaveText('Leather Style Red 1');
  await expect(themeSelect.locator('option[value="winter-1"]')).toHaveText('Winter 1');
  await expect(themeSelect).toHaveValue('metal-1');
  const trigger = themeSelect.locator('..').locator('.custom-select-trigger');
  await trigger.click();
  await expect(themeSelect.locator('..').locator('.custom-select-dropdown').getByText('Metal 1', { exact: true })).toBeVisible();
  if (test.info().project.name === 'chromium') await screenshot(page, 'metal-theme-dropdown-open');
  await page.getByRole('heading', { name: 'General Settings', exact: true }).click();
  await expect(themeSelect.locator('..').locator('.custom-select-dropdown')).not.toHaveClass(/open/);
});

test('applying and saving a theme uses the real configuration handlers', async ({ page }) => {
  await openPage(page, '/configurations');
  const themeSelect = page.locator('select[name="ui_theme"]');
  const selectContainer = themeSelect.locator('..');
  await selectContainer.locator('.custom-select-trigger').click();
  await selectContainer.locator('.custom-select-dropdown').getByText('Matrix 1', { exact: true }).click();
  await page.getByRole('button', { name: 'Apply', exact: true }).first().click();
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'matrix-1');
  await waitForPageResources(page);
  await page.getByRole('button', { name: 'Save', exact: true }).first().click();
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'matrix-1');
  await expect(page.locator('select[name="ui_theme"]')).toHaveValue('matrix-1');
  await waitForPageResources(page);
});

const themeArtwork = new Map([
  ['hacker-1', 'server-room-desktop.webp'],
  ['raumpatrouille-1', 'canvas-desktop.webp'],
  ['raumpatrouille-2', 'canvas-desktop.webp'],
  ['rsi-megademo-1', 'loader.webp'],
  ['winter-1', 'night-desktop.webp'],
]);

for (const theme of newThemes) {
  test(`new bundled theme ${theme} loads on Channels`, async ({ page, request }) => {
    await selectTheme(request, theme);
    const field = enhancedSelectFields.get(theme);
    const artwork = themeArtwork.get(theme);
    const [stylesheet] = await Promise.all([
      page.waitForResponse(response => new URL(response.url()).pathname === `/themes/${theme}/theme.css`),
      field && page.waitForEvent('requestfinished', request =>
        request.resourceType() === 'image' && new URL(request.url()).pathname === field &&
        request.existingResponse()?.ok()),
      theme === 'matrix-1' && page.waitForEvent('requestfinished', request =>
        request.resourceType() === 'font' && new URL(request.url()).pathname.startsWith('/fonts/sharetechmono/') &&
        request.existingResponse()?.ok()),
      artwork && page.waitForEvent('requestfinished', request =>
        request.resourceType() === 'image' && new URL(request.url()).pathname === `/themes/${theme}/assets/${artwork}` &&
        request.existingResponse()?.ok()),
      openPage(page, '/channels?day=2026-10-17'),
    ]);
    expect(stylesheet.ok()).toBeTruthy();
    await expect(page.locator('html')).toHaveAttribute('data-theme', theme);
    await expect(page.locator('html')).toHaveAttribute('data-theme-source', 'bundled');
    await expect(page.locator('.epg-item').first()).toBeVisible();
  });
}

for (const theme of ['tactile-cyan-1', 'glas-3']) {
  test(`${theme} keeps the background fixed and Wanted Channels readable`, async ({ page, request }) => {
    await selectTheme(request, theme);
    await openPage(page, '/configurations');
    const body = page.locator('body');
    await expect.soft(body).toHaveCSS('background-attachment', /^(fixed)(, fixed)*$/);

    for (const id of ['vdr_available_channels', 'vdr_wanted_channels']) {
      const list = page.locator(`#${id}`);
      await expect(list).toBeVisible();
      const largestCorner = await list.evaluate(element => {
        const style = getComputedStyle(element);
        return Math.max(...[style.borderTopLeftRadius, style.borderTopRightRadius,
          style.borderBottomLeftRadius, style.borderBottomRightRadius].map(value => parseFloat(value)));
      });
      expect.soft(largestCorner, `${id} must not clip its first and last rows`).toBeLessThanOrEqual(8);
    }

    await page.evaluate(() => window.scrollTo(0, document.documentElement.scrollHeight));
    await expect.poll(() => page.evaluate(() => window.scrollY)).toBeGreaterThan(0);
    await expect.soft(body).toHaveCSS('background-attachment', /^(fixed)(, fixed)*$/);
  });
}

test('recording filters make real htmx requests and preserve results', async ({ page }) => {
  await openPage(page, '/recordings');
  await expect(page.locator('.recording-item').first()).toBeVisible();
  const response = page.waitForResponse(response =>
    response.url().includes('/recordings') && response.request().headers()['hx-request'] === 'true');
  await page.getByRole('button', { name: 'Refresh recordings', exact: true }).click();
  expect((await response).ok()).toBeTruthy();
  await expect(page.locator('.recording-item').first()).toBeVisible();
  await expect(page.locator('.custom-select-container .custom-select-container')).toHaveCount(0);
});

for (const codec of ['mpeg2', 'h264']) {
  test(`recording Play decodes and seeks across two ${codec} VDR segments`, async ({ page, request }) => {
    await assertRecordingPlayback(page, request, codec);
  });
}

async function assertRecordingPlayback(page, request, codec) {
  const prepared = await request.post(`/__test/recording-media?video=${codec}`);
  expect(prepared.ok(), await prepared.text()).toBeTruthy();
  await openPage(page, '/recordings');
  const recording = page.locator('.recording-item').filter({ hasText: 'The Blue Planet' });
  await recording.getByRole('button', { name: 'Play', exact: true }).click();
  await expect(page).toHaveURL(/\/recordings\/play\/[^/]+$/);
  const video = page.locator('#recording-playback-video');
  if (codec === 'mpeg2') {
    await expect(page.getByRole('status')).toContainText('Use Recording position');
    await expect.poll(() => video.evaluate(element => element.readyState)).toBeGreaterThanOrEqual(2);
  }
  await expect(page.getByRole('status')).toContainText('seek through the full recording', { timeout: 15_000 });
  await expect.poll(() => video.evaluate(element => element.duration)).toBeCloseTo(8, 0);
  const range = await request.get(`${page.url()}/segment-000000.ts`, {
    headers: { Range: 'bytes=0-187', 'Accept-Encoding': 'gzip' },
  });
  expect(range.status()).toBe(206);
  expect(range.headers()['content-type']).toBe('video/mp2t');
  const packet = await range.body();
  expect(packet).toHaveLength(188);
  expect(packet[0]).toBe(0x47);
  await video.evaluate(async element => {
    element.muted = true;
    await element.play();
  });
  await expect.poll(() => video.evaluate(element => element.currentTime)).toBeGreaterThan(0.25);
  await video.evaluate(element => {
    element.pause();
    element.currentTime = 1;
  });
  const dominantColor = () => video.evaluate(element => {
    if (element.seeking || element.readyState < 2) return null;
    const canvas = document.createElement('canvas');
    canvas.width = canvas.height = 1;
    const ctx = canvas.getContext('2d');
    ctx.drawImage(element, 0, 0, 1, 1);
    const [red, , blue] = ctx.getImageData(0, 0, 1, 1).data;
    return red > blue ? 'red' : 'blue';
  });
  await expect.poll(dominantColor).toBe('red');
  await video.evaluate(element => { element.currentTime = 6; });
  await expect.poll(dominantColor).toBe('blue');
  await video.evaluate(element => { element.currentTime = 1; });
  await expect.poll(dominantColor).toBe('red');
  await waitForPageResources(page);
  const statusURL = `${page.url()}/status`;
  await page.getByRole('button', { name: 'Back to recordings', exact: true }).click();
  await expect(page).toHaveURL(/\/recordings$/);
  expect((await request.get(statusURL)).status()).toBe(404);
  await waitForPageResources(page);
}

test('recording Play jumps into unprepared MPEG-2 without encoding the intervening video', async ({ page, request }) => {
  const prepared = await request.post('/__test/recording-media?video=mpeg2-seek');
  expect(prepared.ok(), await prepared.text()).toBeTruthy();
  await openPage(page, '/recordings');
  await page.locator('.recording-item').filter({ hasText: 'The Blue Planet' })
    .getByRole('button', { name: 'Play', exact: true }).click();
  const video = page.getByLabel('Recording player');
  const timeline = page.getByRole('slider', { name: 'Recording position' });
  await expect(timeline).toBeEnabled();
  await expect(timeline).toHaveAttribute('max', /^(35|36)$/);
  await expect.poll(() => video.evaluate(element => element.readyState)).toBeGreaterThanOrEqual(2);
  await video.evaluate(element => { element.muted = true; element.pause(); });
  expect(await video.evaluate(element => element.seekable.end(0))).toBeLessThan(26);
  const response = page.waitForResponse(response => response.url().endsWith('/seek'));
  await timeline.fill('26');
  expect((await response).status()).toBe(204);
  await expect(timeline).toHaveAttribute('aria-valuetext', '0:26 / 0:36');
  await expect.poll(() => recordingFrameColor(video), { timeout: 10_000 }).toBe('blue');
  const base = page.url();
  const status = await (await request.get(`${base}/status`)).json();
  expect(status.offset).toBe(26);
  expect(status.version).toBeTruthy();
  expect((await request.get(`${base}/index.m3u8`)).status()).toBe(404);
  await waitForPageResources(page);
  await page.getByRole('button', { name: 'Back to recordings', exact: true }).click();
  await expect(page).toHaveURL(/\/recordings$/);
  expect((await request.get(`${base}/media/${status.version}/index.m3u8`)).status()).toBe(404);
  await waitForPageResources(page);
});

test('recording Play seeks across copied H.264 recording parts', async ({ page, request }) => {
  const prepared = await request.post('/__test/recording-media?video=h264-seek');
  expect(prepared.ok(), await prepared.text()).toBeTruthy();
  await openPage(page, '/recordings');
  await page.locator('.recording-item').filter({ hasText: 'The Blue Planet' })
    .getByRole('button', { name: 'Play', exact: true }).click();
  await expect(page.getByRole('status')).toContainText('seek through the full recording');
  await waitForPageResources(page);
  const base = page.url();
  // The small fixture remuxes fully before the first poll. Open a copy
  // starting in the second part, then jump back to media outside that stream.
  const initialSeek = await request.post(`${base}/seek`, { form: { position: '26.4' } });
  expect(initialSeek.status()).toBe(204);
  await page.reload();
  const video = page.getByLabel('Recording player');
  const timeline = page.getByRole('slider', { name: 'Recording position' });
  await expect(timeline).toBeEnabled();
  await expect.poll(() => recordingFrameColor(video)).toBe('blue');
  const first = await (await request.get(`${base}/status`)).json();
  expect(first.offset).toBeGreaterThan(24);
  expect(first.offset).toBeLessThan(29);
  expect(first.offset).not.toBe(26.4);
  const seekBack = page.waitForResponse(response => response.url().endsWith('/seek'));
  await timeline.fill('1');
  expect((await seekBack).status()).toBe(204);
  await expect.poll(() => recordingFrameColor(video)).toBe('red');
  expect((await request.get(`${base}/media/${first.version}/index.m3u8`)).status()).toBe(404);
  await waitForPageResources(page);
  await page.getByRole('button', { name: 'Back to recordings', exact: true }).click();
  await waitForPageResources(page);
});

function recordingFrameColor(video) {
  return video.evaluate(element => {
    if (element.seeking || element.readyState < 2) return null;
    const canvas = document.createElement('canvas');
    canvas.width = canvas.height = 1;
    const ctx = canvas.getContext('2d');
    ctx.drawImage(element, 0, 0, 1, 1);
    const [red, , blue] = ctx.getImageData(0, 0, 1, 1).data;
    return blue > red ? 'blue' : 'red';
  });
}

test('recording Play plays and seeks in an AAC-LATM radio recording', async ({ page, request }) => {
  // The headless Firefox container has no audio sink for unmuted autoplay.
  await page.addInitScript(() => {
    document.addEventListener('loadstart', ({ target }) => {
      if (target instanceof HTMLAudioElement) target.muted = true;
    }, true);
  });
  const prepared = await request.post('/__test/recording-media?video=radio');
  expect(prepared.ok(), await prepared.text()).toBeTruthy();
  await openPage(page, '/recordings');
  await page.locator('.recording-item').filter({ hasText: 'The Blue Planet' })
    .getByRole('button', { name: 'Play', exact: true }).click();
  const timeline = page.getByRole('slider', { name: 'Recording position' });
  await expect(timeline).toBeEnabled();
  const player = page.getByLabel('Recording player');
  const base = page.url();
  const playlist = await request.get(`${base}/index.m3u8`);
  expect(playlist.ok()).toBeTruthy();
  expect(await playlist.text()).toContain('segment-000001.ts');
  await expect.poll(() => player.evaluate(element => element.duration)).toBeCloseTo(8, 0);
  await player.evaluate(element => { element.muted = true; element.pause(); });
  await timeline.fill('6');
  await expect.poll(() => player.evaluate(element => !element.seeking && element.currentTime >= 6)).toBeTruthy();
  expect(await player.evaluate(element => element.tagName)).toBe('AUDIO');
  await waitForPageResources(page);

  // The short fixture converts before the first poll. Open a stream from
  // the second part so the slider must request an unprepared earlier section.
  const jump = await request.post(`${base}/seek`, { form: { position: '5' } });
  expect(jump.status()).toBe(204);
  await page.reload();
  await expect(timeline).toBeEnabled();
  await expect.poll(() => player.evaluate(element => element.readyState)).toBeGreaterThanOrEqual(2);
  const first = await (await request.get(`${base}/status`)).json();
  expect(first).toMatchObject({ offset: 5, audioOnly: true });
  const seekBack = page.waitForResponse(response => response.url().endsWith('/seek'));
  await timeline.fill('1');
  expect((await seekBack).status()).toBe(204);
  await expect(timeline).toBeEnabled();
  await expect.poll(() => player.evaluate(element => element.readyState)).toBeGreaterThanOrEqual(2);
  const second = await (await request.get(`${base}/status`)).json();
  expect(second).toMatchObject({ offset: 1, audioOnly: true });
  expect(second.duration).toBe(first.duration);
  expect(second.duration).toBeCloseTo(8, 0);
  expect(second.version).not.toBe(first.version);
  expect((await request.get(`${base}/media/${first.version}/index.m3u8`)).status()).toBe(404);
  expect(await player.evaluate(element => element.tagName)).toBe('AUDIO');
  await player.evaluate(element => { element.muted = true; return element.play(); });
  await expect(timeline).toHaveAttribute('aria-valuetext',
    new RegExp(`^0:0[2-8] / 0:0${Math.floor(second.duration)}$`));
  await waitForPageResources(page);
  await page.getByRole('button', { name: 'Back to recordings', exact: true }).click();
  await waitForPageResources(page);
});

test('recording toolbar fits two equal themed panels on desktop and mobile', async ({ page, request }) => {
  await selectTheme(request, 'winter-1');
  const prepared = await request.post('/__test/recording-media?video=mpeg2-seek');
  expect(prepared.ok(), await prepared.text()).toBeTruthy();
  await openPage(page, '/recordings');
  await page.locator('.recording-item').filter({ hasText: 'The Blue Planet' })
    .getByRole('button', { name: 'Play', exact: true }).click();
  const toolbar = page.locator('main .toolbar');
  const status = toolbar.getByRole('status');
  const slider = toolbar.getByRole('slider', { name: 'Recording position' });
  await expect(slider).toBeEnabled();
  await waitForPageResources(page);
  const surface = await toolbar.evaluate(element => getComputedStyle(element).backgroundImage);
  expect(surface).not.toBe('none');
  const timeline = toolbar.locator('#recording-playback-timeline');
  for (const panel of [status, timeline]) {
    await expect(panel).toHaveCSS('background-image', surface);
    await expect(panel).toHaveCSS('font-family', /^Georgia,/);
  }

  const checkPanels = async () => {
    const [bar, left, right] = await Promise.all([toolbar.boundingBox(), status.boundingBox(), timeline.boundingBox()]);
    expect(Math.abs(left.width - right.width)).toBeLessThan(1);
    expect(Math.abs(left.height - right.height)).toBeLessThan(1);
    expect(left.y).toBeCloseTo(right.y);
    expect(left.x).toBeGreaterThan(bar.x);
    expect(right.x + right.width).toBeLessThan(bar.x + bar.width);
    expect(left.y + left.height).toBeLessThan(bar.y + bar.height);
    for (const panel of [status, timeline]) {
      expect(await panel.evaluate(element => element.scrollWidth <= element.clientWidth)).toBeTruthy();
    }
    return { bar, left };
  };
  const { bar, left } = await checkPanels();
  const heading = await toolbar.locator('.recording-playback-heading').boundingBox();
  expect(left.x).toBeGreaterThan(heading.x + heading.width);
  expect(bar.height).toBeLessThanOrEqual(heading.height + 40);

  await page.setViewportSize({ width: 320, height: 720 });
  const mobile = await checkPanels();
  const mobileHeading = await toolbar.locator('.recording-playback-heading').boundingBox();
  expect(mobile.left.y).toBeGreaterThan(mobileHeading.y + mobileHeading.height);
  expect(mobile.left.height).toBeLessThanOrEqual(80);
  await waitForPageResources(page);
  await page.getByRole('button', { name: 'Back to recordings', exact: true }).click();
  await waitForPageResources(page);
});

test.describe('recording navigation with browser authentication', () => {
  // Unload requests can outlive Playwright's injected per-page Authorization header.
  test.use({ extraHTTPHeaders: {} });

  test('browser back releases a recording that is still preparing', async ({ page, request, context }) => {
    const authPage = await context.newPage();
    const challenge = await authPage.goto('/recordings/play/unknown-viewer/status');
    expect(challenge?.status()).toBe(404);
    await authPage.close();
    const prepared = await request.post('/__test/recording-media');
    expect(prepared.ok(), await prepared.text()).toBeTruthy();
    await openPage(page, '/recordings');
    const recording = page.locator('.recording-item').filter({ hasText: 'The Blue Planet' });
    await recording.getByRole('button', { name: 'Play', exact: true }).click();
    await expect(page).toHaveURL(/\/recordings\/play\/[^/]+$/);
    await expect(page.getByRole('status')).toHaveText('Preparing playback…');
    await waitForPageResources(page);
    const statusURL = `${page.url()}/status`;
    expect((await request.get(statusURL)).status()).toBe(200);
    await page.goBack();
    await expect(page).toHaveURL(/\/recordings$/);
    await expect.poll(async () => (await request.get(statusURL)).status()).toBe(404);
    await waitForPageResources(page);
  });
});

test('Episodes sort groups recordings and updates the list after deletion', async ({ page, request }) => {
  expect((await request.post('/__test/recording-episodes')).ok()).toBeTruthy();
  await openPage(page, '/recordings');
  await expect(page.locator('.recording-item')).toHaveCount(5);
  const sort = page.locator('#sort').locator('..');
  await sort.locator('.custom-select-trigger').click();
  await sort.getByRole('option', { name: 'Episodes: Count', exact: true }).click();
  const group = page.locator('.recording-episode-group');
  await expect(group.getByRole('heading', { name: 'City Stories', exact: true })).toBeVisible();
  await expect(group.getByText('2 episodes', { exact: true })).toBeVisible();
  await expect(page.locator('.recording-item')).toHaveCount(2);
  await expect(group.getByRole('button', { name: 'Play', exact: true })).toHaveCount(2);
  await expect(group.getByRole('link', { name: 'Archive', exact: true })).toHaveCount(2);
  const surfaces = await group.evaluate(element => {
    const episode = element.querySelector('.recording-item');
    return {
      groupBackground: getComputedStyle(element).backgroundImage,
      episodeBackground: getComputedStyle(episode).backgroundImage,
      inset: episode.getBoundingClientRect().left - element.getBoundingClientRect().left,
    };
  });
  expect(surfaces.groupBackground).not.toBe('none');
  expect(surfaces.groupBackground).not.toBe(surfaces.episodeBackground);
  expect(surfaces.inset).toBeGreaterThan(1);

  await page.getByRole('searchbox', { name: 'Search' }).pressSequentially('Finale');
  await expect(group.locator('.recording-item')).toHaveCount(1);
  await expect(group.getByText('2 episodes', { exact: true })).toBeVisible();
  const refreshed = page.waitForResponse(response => new URL(response.url()).pathname === '/recordings/refresh');
  await page.getByRole('button', { name: 'Refresh recordings', exact: true }).click();
  expect((await refreshed).ok()).toBeTruthy();
  await expect(group.getByRole('heading', { name: 'City Stories Finale' })).toBeVisible();

  await page.getByRole('searchbox', { name: 'Search' }).press('ControlOrMeta+a');
  await page.getByRole('searchbox', { name: 'Search' }).press('Backspace');
  await expect(group.locator('.recording-item')).toHaveCount(2);
  page.once('dialog', dialog => dialog.accept());
  await group.locator('.recording-item').filter({ hasText: 'City Stories Finale' })
    .getByRole('button', { name: 'Delete', exact: true }).click();
  await expect(page.getByText('No episode groups found')).toBeVisible();
  await expect(page.locator('.recording-item')).toHaveCount(0);
});

test('htmx fragment selects initialize exactly once', async ({ page }) => {
  await openPage(page, '/recordings');
  await page.evaluate(() => {
    const fragment = document.createElement('div');
    fragment.id = 'fragment-probe';
    const select = document.createElement('select');
    select.setAttribute('aria-label', 'Fragment choice');
    select.add(new Option('First choice', 'first'));
    select.add(new Option('Second choice', 'second'));
    fragment.append(select);
    document.querySelector('main').append(fragment);
    window.htmx.trigger(fragment, 'htmx:load', { elt: fragment });
    window.htmx.trigger(fragment, 'htmx:load', { elt: fragment });
  });
  const fragment = page.locator('#fragment-probe');
  await expect(fragment.locator('.custom-select-trigger')).toHaveCount(1);
  await fragment.locator('.custom-select-trigger').click();
  await fragment.locator('.custom-select-dropdown').getByText('Second choice', { exact: true }).click();
  await expect(fragment.getByRole('combobox', { name: 'Fragment choice', exact: true })).toHaveCount(1);
  await expect(fragment.locator('select')).toHaveValue('second');
});

test('mobile menu remains usable', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await openPage(page, '/channels?day=2026-10-17');
  await page.getByLabel('Menu', { exact: true }).click();
  await page.getByRole('link', { name: 'Recordings', exact: true }).click();
  await expect(page).toHaveURL(/\/recordings$/);
  await expect(page.locator('.recording-item').first()).toBeVisible();
});

test('TV Guide switches layouts and preserves filters and channel through day navigation', async ({ page, request }) => {
  await prepareGuide(request);
  await openPage(page, guideURL.replace('&view=guide', ''));
  await expect(page.locator('#playing-view')).toHaveValue('list');
  await expect(page.locator('.playing-pager')).toBeHidden();
  await choosePlayingOption(page, 'playing-view', 'TV Guide');
  await expect(page.locator('.playing-guide')).toBeVisible();
  await expect(page.locator('#playing-start')).toHaveValue('18:00');
  await choosePlayingOption(page, 'channel-jump', 'Guide Channel 9');
  await expect(page.locator('#ch-9')).toBeFocused();
  await choosePlayingOption(page, 'playing-start', '19:00');
  await expect(page).toHaveURL(/start=19%3A00/);
  await expect(page.locator('#channel-jump')).toHaveValue('ch-9');
  await page.getByRole('link', { name: 'Next day', exact: true }).click();
  const url = new URL(page.url());
  expect(url.searchParams.get('day')).toBe('2026-10-18');
  expect(url.searchParams.get('view')).toBe('guide');
  expect(url.searchParams.get('start')).toBe('19:00');
  expect(url.searchParams.get('end')).toBe('21:00');
  expect(url.searchParams.get('channel-jump')).toBe('ch-9');
  await expect(page.locator('#channel-jump')).toHaveValue('ch-9');
  await page.getByRole('link', { name: 'Previous day', exact: true }).click();
  await expect(page.locator('#ch-9')).toBeVisible();
  await choosePlayingOption(page, 'playing-view', 'List View');
  await expect(page.locator('.playing-pager')).toBeHidden();
  await expect(page.locator('.playing-group:visible')).toHaveCount(8);
});

test('Playing Today hourly dropdowns advance invalid ends, preserve later ends and disable earlier options', async ({ page }) => {
  for (const view of ['list', 'guide']) {
    await openPage(page, `/playing?day=2026-10-17&start=06:00&end=07:00&view=${view}`);
    await expect(page.locator('#playing-start option')).toHaveCount(24);
    await expect(page.locator('#playing-end option')).toHaveCount(25);
    expect(await page.locator('#playing-end option').evaluateAll(options => options.map(option => option.value)))
      .toEqual(Array.from({ length: 25 }, (_, hour) => `${String(hour).padStart(2, '0')}:00`));
    await choosePlayingOption(page, 'playing-start', '07:00');
    await expect(page.locator('#playing-start')).toHaveValue('07:00');
    await expect(page.locator('#playing-end')).toHaveValue('08:00');
    expect(new URL(page.url()).searchParams.get('end')).toBe('08:00');
    const wrapper = page.locator('#playing-end').locator('..');
    const trigger = wrapper.getByRole('combobox');
    await trigger.click();
    const disabled = wrapper.getByRole('option', { name: '07:00', exact: true });
    await expect(disabled).toHaveAttribute('aria-disabled', 'true');
    expect(await disabled.evaluate(option => Number(getComputedStyle(option).opacity))).toBeLessThan(1);
    await disabled.click({ force: true });
    await expect(page.locator('#playing-end')).toHaveValue('08:00');
    await trigger.focus();
    await page.keyboard.press('Home');
    await Promise.all([page.waitForEvent('load'), page.keyboard.press('Enter')]);
    await expect(page.locator('#playing-end')).toHaveValue('08:00');
    await choosePlayingOption(page, 'playing-end', '09:00');
    await expect(page.locator('#playing-end')).toHaveValue('09:00');
    await choosePlayingOption(page, 'playing-start', '06:00');
    await expect(page.locator('#playing-start')).toHaveValue('06:00');
    await expect(page.locator('#playing-end')).toHaveValue('09:00');
    await choosePlayingOption(page, 'playing-start', '23:00');
    await expect(page.locator('#playing-start')).toHaveValue('23:00');
    await expect(page.locator('#playing-end')).toHaveValue('24:00');
    await expect(page.locator('#playing-end option:disabled')).toHaveCount(24);
    await page.getByRole('link', { name: 'Next day', exact: true }).click();
    await expect(page.locator('#playing-end')).toHaveValue('24:00');
    expect(new URL(page.url()).searchParams.get('view')).toBe(view);
    await waitForPageResources(page);
    await page.reload();
    await waitForPageResources(page);
    await expect(page.locator('#playing-start')).toHaveValue('23:00');
    await expect(page.locator('#playing-end')).toHaveValue('24:00');
  }
});

test('TV Guide pages channels, restores history and adapts to viewport changes', async ({ page, request }) => {
  await prepareGuide(request);
  await openPage(page, guideURL);
  const previous = page.getByRole('button', { name: 'Previous channels', exact: true });
  const next = page.getByRole('button', { name: 'Next channels', exact: true });
  await expect(previous).toBeDisabled();
  const count = await page.locator('.playing-group:visible').count();
  const initialHeight = await page.locator('.playing-groups').evaluate(grid => grid.style.getPropertyValue('--guide-timeline-height'));
  expect(count).toBeGreaterThan(1);
  expect(count).toBeLessThan(9);
  await next.click();
  expect(await page.locator('.playing-groups').evaluate(grid => grid.style.getPropertyValue('--guide-timeline-height'))).toBe(initialHeight);
  await expect(page.locator(`#ch-${count + 1}`)).toBeFocused();
  const secondPage = page.url();
  await next.click();
  await page.goBack();
  await expect(page).toHaveURL(secondPage);
  await expect(page.locator(`#ch-${count + 1}`)).toBeVisible();
  await page.goForward();
  await choosePlayingOption(page, 'channel-jump', 'Guide Channel 9');
  await expect(next).toBeDisabled();
  await expect(page.locator('#ch-9')).toBeFocused();
  await page.setViewportSize({ width: 390, height: 844 });
  await expect(page.locator('.playing-group:visible')).toHaveCount(1);
  await expect(page.locator('#ch-9')).toBeVisible();
  await assertGuideLayout(page);
  await page.reload();
  await expect(page.locator('#ch-9')).toBeVisible();
  await expect(page.locator('#channel-jump').locator('..').getByRole('combobox')).toHaveText('Guide Channel 9');
  await page.setViewportSize({ width: 1440, height: 1000 });
  await expect(page.locator('#ch-9')).toBeVisible();
  await expect(next).toBeDisabled();
  await previous.click();
  await expect(next).toBeEnabled();
});

test('TV Guide aligns two, three and one programmes within the same hour and fills missing data', async ({ page, request }) => {
  await prepareGuide(request);
  await openPage(page, guideURL.replace('end=21:00', 'end=19:00'));
  await assertGuideLayout(page);
  for (const [channel, count] of [[1, 2], [2, 3], [3, 1]]) {
    const group = page.locator(`.playing-group[aria-labelledby="ch-${channel}"]`);
    await expect(group.locator('.guide-slot')).toHaveCount(count);
    const durations = await group.locator('.guide-slot').evaluateAll(slots => slots.map(slot => Number(slot.dataset.guideDuration)));
    expect(durations).toEqual(Array(count).fill(3600 / count));
  }
  await expect(page.locator('.playing-group[aria-labelledby="ch-3"] time')).toHaveText('17:00-22:00');
  await expect(page.locator('.playing-group[aria-labelledby="ch-1"]')).not.toContainText('Late Night Culture');
  await choosePlayingOption(page, 'channel-jump', 'Guide Channel 5');
  const missing = page.locator('.playing-group[aria-labelledby="ch-5"]');
  await expect(missing.locator('.guide-gap')).toHaveCount(1);
  await expect(missing).toContainText('No programme information');
  await expect(missing.getByRole('button', { name: 'Record', exact: true })).toHaveCount(0);
  await expect(missing.locator('.guide-slot')).toHaveAttribute('data-guide-duration', '3600');
  await assertGuideLayout(page);
});

test('TV Guide keeps clipped short programmes readable on a shared scale', async ({ page, request }) => {
  await prepareGuide(request, 'morning');
  await openPage(page, '/playing?day=2026-10-17&start=07:00&end=08:00&view=guide');
  for (const width of [1440, 390]) {
    await page.setViewportSize({ width, height: 844 });
    await choosePlayingOption(page, 'channel-jump', 'Guide Channel 9');
    const group = page.locator('.playing-group[aria-labelledby="ch-9"]');
    await expect(group.locator('.guide-slot')).toHaveCount(2);
    await expect(group.locator('.guide-slot').first()).toHaveAttribute('data-guide-duration', '60');
    await expect(group.locator('.guide-slot').last()).toHaveAttribute('data-guide-duration', '3540');
    await assertGuideLayout(page);
  }
});

test('TV Guide keeps the first row compact with dense off-page programmes and preserves global alignment', async ({ page, request }) => {
  for (const theme of ['metal-1', 'spaceship-cyan-dark']) {
    await selectTheme(request, theme);
    await prepareGuide(request, 'dense');
    await openPage(page, '/playing?day=2026-10-17&start=09:00&end=11:00&view=guide');
    for (const width of [1440, 390]) {
      await page.setViewportSize({ width, height: 1000 });
      await choosePlayingOption(page, 'channel-jump', 'Das Erste HD');
      await assertGuideLayout(page);
      const first = page.locator('.playing-group[aria-labelledby="ch-1"] .guide-slot').first();
      const height = await first.evaluate(slot => slot.getBoundingClientRect().height);
      expect(height, 'Full subtitles must remain readable without restoring oversized first-row spacing').toBeLessThanOrEqual(400);
      await expect(first.locator('.channels-title')).toHaveText('Morning panorama with regional views');
      await expect(first.locator('.epg-subtitle')).toBeVisible();
      await expect(first.locator('.epg-subtitle')).toHaveText("Regional stories, landscapes and interviews with detailed background information about today's morning programme");
      const timelineHeight = await page.locator('.playing-groups').evaluate(grid =>
        parseFloat(grid.style.getPropertyValue('--guide-timeline-height')));
      await choosePlayingOption(page, 'channel-jump', 'Guide Channel 9');
      await assertGuideLayout(page);
      const boundary = await page.locator('.playing-group[aria-labelledby="ch-9"]').evaluate(group =>
        [...group.querySelectorAll('.guide-slot')].find(slot =>
          Number(slot.dataset.guideOffset) + Number(slot.dataset.guideDuration) === 600).getBoundingClientRect().bottom -
        group.querySelector('.epg-list').getBoundingClientRect().top);
      expect(Math.abs(boundary - height), '09:10 must stay aligned across channel pages').toBeLessThanOrEqual(1);
      expect(await page.locator('.playing-groups').evaluate(grid =>
        parseFloat(grid.style.getPropertyValue('--guide-timeline-height')))).toBe(timelineHeight);
    }
  }
});

test('TV Guide keeps a full-day morning window compact despite an off-page one-minute programme', async ({ page, request }) => {
  for (const theme of ['metal-1', 'spaceship-cyan-dark']) {
    await selectTheme(request, theme);
    await prepareGuide(request, 'morning');
    await openPage(page, '/playing?day=2026-10-17&start=07:00&end=24:00&view=guide');
    for (const width of [1440, 390]) {
      await page.setViewportSize({ width, height: 1000 });
      await choosePlayingOption(page, 'channel-jump', 'arte HD');
      await assertGuideLayout(page);
      const morning = page.locator('.playing-group[aria-labelledby="ch-3"] .guide-slot').first();
      await expect(morning).toContainText('ARD-Morgenmagazin');
      await expect(morning.locator('time')).toHaveText('05:30-09:00');
      const height = await morning.evaluate(slot => slot.getBoundingClientRect().height);
      expect(height, 'The 09:00 programme must be reachable without a giant morning card').toBeLessThanOrEqual(700);
      const timelineHeight = await page.locator('.playing-groups').evaluate(grid =>
        parseFloat(grid.style.getPropertyValue('--guide-timeline-height')));
      expect(timelineHeight, 'A clipped minute must not magnify the entire day').toBeLessThanOrEqual(2500);
      await choosePlayingOption(page, 'channel-jump', 'Guide Channel 9');
      await expect(page.locator('.playing-group[aria-labelledby="ch-9"] .guide-slot').first())
        .toHaveAttribute('data-guide-duration', '60');
      await assertGuideLayout(page);
      const boundary = await page.locator('.playing-group[aria-labelledby="ch-9"]').evaluate(group =>
        group.querySelectorAll('.guide-slot')[1].getBoundingClientRect().bottom -
        group.querySelector('.epg-list').getBoundingClientRect().top);
      expect(Math.abs(boundary - height), '09:00 must keep the same position on another channel page').toBeLessThanOrEqual(1);
      expect(await page.locator('.playing-groups').evaluate(grid =>
        parseFloat(grid.style.getPropertyValue('--guide-timeline-height')))).toBe(timelineHeight);
    }
  }
});

test('TV Guide preserves overlapping programme entries without covering their actions', async ({ page, request }) => {
  for (const theme of ['metal-1', 'spaceship-2']) {
    await selectTheme(request, theme);
    await prepareGuide(request, 'overlap');
    await openPage(page, guideURL.replace('end=21:00', 'end=19:00'));
    for (const width of [1440, 390]) {
      await page.setViewportSize({ width, height: 844 });
      await assertGuideLayout(page);
      const group = page.locator('.playing-group[aria-labelledby="ch-1"]');
      await expect(group.locator('.guide-slot')).toHaveCount(3);
      const slots = await group.locator('.guide-slot').evaluateAll(slots => slots.map(slot => {
        const { left, right, top, bottom } = slot.getBoundingClientRect();
        return { left, right, top, bottom };
      }));
      for (let i = 0; i < slots.length; i++) {
        for (let j = i + 1; j < slots.length; j++) {
          const a = slots[i], b = slots[j];
          expect(a.right <= b.left + 1 || b.right <= a.left + 1 || a.bottom <= b.top + 1 || b.bottom <= a.top + 1,
            'Overlapping EPG entries must occupy separate lanes').toBeTruthy();
        }
      }
    }
  }
});

test('TV Guide supports keyboard selection, programme information and real recording actions', async ({ page, request }) => {
  await prepareGuide(request);
  await openPage(page, guideURL);
  const trigger = page.locator('#channel-jump').locator('..').getByRole('combobox');
  await trigger.focus();
  await page.keyboard.press('Enter');
  await page.keyboard.press('End');
  await page.keyboard.press('Enter');
  await expect(page.locator('#ch-9')).toBeFocused();
  await page.keyboard.press('Shift+Tab');
  await choosePlayingOption(page, 'channel-jump', 'Das Erste HD');
  const first = page.locator('.playing-group:visible').first();
  await expect(first.getByRole('button', { name: 'Scheduled', exact: true })).toBeDisabled();
  const popupEvent = page.waitForEvent('popup');
  await first.getByRole('link', { name: 'Information', exact: true }).first().click();
  const popup = await popupEvent;
  await expect(popup.locator('.event-popup')).toBeVisible();
  await expect(popup.locator('.epg-subtitle')).toHaveText("A longer subtitle with details about this evening's programme");
  await popup.close();
  await first.getByRole('button', { name: 'Record', exact: true }).first().click();
  await expect(page).toHaveURL(/\/timers$/);
  await page.goBack();
  await page.reload();
  await expect(page.locator('.playing-group:visible').first().getByRole('button', { name: 'Scheduled', exact: true })).toHaveCount(2);
});

test('TV Guide handles empty schedules, invalid views and unrecognised channel anchors', async ({ page, request }) => {
  await prepareGuide(request, 'empty');
  await openPage(page, guideURL);
  await expect(page.getByText('No programs found', { exact: true })).toBeVisible();
  await expect(page.locator('.playing-pager')).toBeHidden();
  const invalid = await request.get('/playing?view=bogus');
  expect(invalid.status()).toBe(400);
  await selectTheme(request, 'metal-1');
  await prepareGuide(request);
  await openPage(page, `${guideURL}&channel-jump=missing#%ZZ`);
  await expect(page.locator('#ch-1')).toBeVisible();
  await expect(page.getByRole('button', { name: 'Previous channels', exact: true })).toBeDisabled();
});

test('TV Guide remains readable without JavaScript and hides recording actions from viewers', async ({ browser, request }) => {
  await prepareGuide(request);
  const response = await request.get(guideURL, {
    headers: { Authorization: `Basic ${Buffer.from('viewer:test-password').toString('base64')}` },
  });
  expect(response.ok()).toBeTruthy();
  const html = await response.text();
  expect(html).toContain('Information');
  expect(html).not.toContain('action="/timers/create"');
  const context = await browser.newContext({
    javaScriptEnabled: false,
    httpCredentials: { username: 'admin', password: 'test-password' },
    baseURL: 'http://127.0.0.1:18763',
  });
  try {
    const page = await context.newPage();
    await routeResources(page, []);
    await page.goto(guideURL);
    await expect(page.locator('.playing-group:visible')).toHaveCount(9);
    await page.locator('#playing-view').selectOption('list');
    await page.getByRole('button', { name: 'Apply', exact: true }).click();
    await expect(page.locator('.playing-guide')).toHaveCount(0);
  } finally {
    await context.close();
  }
});

for (const colorScheme of ['light', 'dark']) {
  test(`system ${colorScheme} TV Guide follows browser preference`, async ({ page, request }) => {
    await selectTheme(request, 'system');
    await prepareGuide(request);
    await page.emulateMedia({ colorScheme });
    await openPage(page, guideURL);
    await expect(page.locator('html')).not.toHaveAttribute('data-theme');
    await assertGuideLayout(page);
    const before = await page.locator('body').evaluate(body => getComputedStyle(body).backgroundColor);
    await page.emulateMedia({ colorScheme: colorScheme === 'light' ? 'dark' : 'light' });
    await expect.poll(() => page.locator('body').evaluate(body => getComputedStyle(body).backgroundColor)).not.toBe(before);
    await page.setViewportSize({ width: 390, height: 844 });
    await assertGuideLayout(page);
  });
}

for (const theme of matrixThemes) {
  test(`${theme} TV Guide fits desktop, intermediate and mobile widths`, async ({ page, request }) => {
    await selectTheme(request, theme);
    await prepareGuide(request);
    await openPage(page, guideURL);
    for (const width of [1440, 769, 390]) {
      await page.setViewportSize({ width, height: 1000 });
      await assertGuideLayout(page);
      const controls = await page.locator('.playing-toolbar .custom-select-trigger, .playing-toolbar .btn-nav')
        .evaluateAll(elements => elements.map(element => {
          const style = getComputedStyle(element);
          return {
            height: element.getBoundingClientRect().height,
            fontSize: style.fontSize,
            paddingTop: style.paddingTop,
            paddingBottom: style.paddingBottom,
            borderRadius: style.borderRadius,
          };
        }));
      expect(controls).toHaveLength(6);
      for (const control of controls) {
        expect(control).toEqual(controls[0]);
      }
      await choosePlayingOption(page, 'channel-jump', 'Guide Channel 9');
      await expect(page.locator('#ch-9')).toBeFocused();
      await assertGuideLayout(page);
      await choosePlayingOption(page, 'channel-jump', 'Das Erste HD');
    }
  });
}

test('timer fixtures expose recording, inactive and conflict states', async ({ page }) => {
  await openPage(page, '/timers?day=2026-10-17');
  await expect(page.getByRole('button', { name: 'Recording', exact: true }).first()).toBeDisabled();
  await expect(page.getByRole('button', { name: 'Enable', exact: true }).first()).toBeVisible();
  await expect(page.locator('.timer-item.collision').first()).toBeVisible();
  await expect(page.locator('.timer-item.conflict').first()).toBeVisible();
});

test('timer zoom opens only from Zoom and can move between station rows', async ({ page }) => {
  await openPage(page, '/timers?day=2026-10-17');
  const overview = page.locator('#timer-overview');
  const hours = overview.locator('.timeline-hours');
  const zoom = page.locator('#timer-zoom');
  const lens = overview.locator('.timer-lens');
  const range = zoom.locator('#timer-zoom-range');
  const axis = await hours.boundingBox();
  const toggle = page.getByRole('button', { name: 'Zoom', exact: true });
  const evening = { position: { x: axis.width * 20.5 / 24, y: axis.height / 2 } };

  await hours.hover(evening);
  await expect(zoom).toBeHidden();
  await expect(hours).not.toHaveCSS('cursor', 'crosshair');
  await hours.click(evening);
  await expect(zoom).toBeHidden();
  await toggle.click();
  await expect(toggle).toHaveAttribute('aria-expanded', 'true');
  await hours.click(evening);
  await expect(range).toHaveText('19:00–22:00');
  const lensBox = await lens.boundingBox();
  expect(Math.abs(lensBox.width - axis.width / 8)).toBeLessThan(1);
  expect(Math.abs(lensBox.x - axis.x - axis.width * 19 / 24)).toBeLessThan(1);
  const lastTrack = await overview.locator('.timeline-track').last().boundingBox();
  const pane = await zoom.boundingBox();
  expect(pane.y - (lastTrack.y + lastTrack.height)).toBeGreaterThanOrEqual(12);
  await expect(zoom.locator('.timer-zoom-hours span')).toHaveText(
    ['19:00', '19:30', '20:00', '20:30', '21:00', '21:30', '22:00']);
  const firstTrack = await overview.locator('.timeline-track').nth(0).boundingBox();
  const secondTrack = await overview.locator('.timeline-track').nth(1).boundingBox();
  const gapY = (firstTrack.y + firstTrack.height + secondTrack.y) / 2;
  await page.mouse.move(axis.x + axis.width * 18.5 / 24, gapY);
  await expect(overview.locator('.timer-overview-hit-area:hover')).toHaveCSS('cursor', 'crosshair');
  await expect(range).toHaveText('19:00–22:00');
  await page.locator('footer').hover();
  await expect(zoom).toBeVisible();

  await overview.locator('.timer-overview-hit-area').click({
    position: { x: axis.width - 2, y: gapY - axis.y },
  });
  await expect(range).toHaveText('21:00–24:00');
  const film = zoom.getByRole('button', { name: /Conflicting film.*continues before/ });
  const original = overview.locator('.timeline-block').filter({ hasText: 'Conflicting film' });
  await expect(film).toHaveCSS('background-color', await original.evaluate(el => getComputedStyle(el).backgroundColor));
  const track = await film.locator('..').boundingBox();
  const filmBox = await film.boundingBox();
  expect(Math.abs(filmBox.x - track.x)).toBeLessThan(2);
  expect(Math.abs(filmBox.width - track.width / 6)).toBeLessThan(2);
  await hours.hover({ position: { x: 2, y: axis.height / 2 } });
  await expect(range).toHaveText('21:00–24:00');
  await film.focus();
  await expect(zoom.getByRole('status')).toContainText('Conflicting film (20:00–21:30)');
  await toggle.click();
  await expect(toggle).toHaveAttribute('aria-expanded', 'false');
  await expect(zoom).toBeHidden();
});

test('timer zoom drags from the grab point even when the pointer leaves the timeline', async ({ page }) => {
  await openPage(page, '/timers?day=2026-10-17');
  await page.getByRole('button', { name: 'Zoom', exact: true }).click();
  const lens = page.getByRole('slider', { name: 'Zoom window' });
  const range = page.locator('#timer-zoom-range');
  await expect(range).toHaveText('16:00–19:00');
  const box = await lens.boundingBox();
  const grabX = box.x + box.width / 4;
  const grabY = box.y + box.height / 2;
  const outsideY = box.y + box.height + 5;

  await page.mouse.move(grabX, grabY);
  await page.mouse.down();
  await expect(lens).toHaveCSS('cursor', 'grabbing');
  await expect(range).toHaveText('16:00–19:00');
  await page.mouse.move(grabX + box.width * 2 / 3, outsideY);
  await expect(range).toHaveText('18:00–21:00');
  await page.mouse.up();
  await page.mouse.move(grabX, grabY);
  await expect(lens).toHaveCSS('cursor', 'grab');
  await expect(range).toHaveText('18:00–21:00');
});

test('timer zoom supports keyboard bounds, 15-minute steps, and Escape focus', async ({ page }) => {
  await openPage(page, '/timers?day=2026-10-17');
  const toggle = page.getByRole('button', { name: 'Zoom', exact: true });
  const slider = page.getByRole('slider', { name: 'Zoom window' });
  await toggle.press('Enter');
  await expect(slider).toBeFocused();
  await slider.press('Home');
  await expect(slider).toHaveAttribute('aria-valuetext', '00:00–03:00');
  const zoom = page.getByRole('region', { name: '3-hour zoom' });
  await expect(zoom).toBeVisible();
  await expect(zoom.getByRole('button')).toHaveCount(0);
  await expect(zoom).not.toContainText('No timers in this window');
  await slider.press('ArrowRight');
  await expect(slider).toHaveAttribute('aria-valuetext', '00:15–03:15');
  await slider.press('End');
  await expect(slider).toHaveAttribute('aria-valuetext', '21:00–24:00');
  await slider.press('Escape');
  await expect(slider).toBeHidden();
  await expect(toggle).toBeFocused();
});

test.describe('timer zoom on touch', () => {
  test.use({ hasTouch: true, viewport: { width: 390, height: 844 } });

  test('timer zoom opens from Zoom on touch and reveals the full timer title and times', async ({ page }) => {
    await openPage(page, '/timers?day=2026-10-17');
    const zoom = page.locator('#timer-zoom');
    const hours = page.locator('#timer-overview .timeline-hours');
    const axis = await hours.boundingBox();
    const evening = { position: { x: axis.width * 20.5 / 24, y: axis.height / 2 } };
    await hours.tap(evening);
    await expect(zoom).toBeHidden();
    await page.getByRole('button', { name: 'Zoom', exact: true }).tap();
    await hours.tap(evening);
    await expect(zoom.locator('#timer-zoom-range')).toHaveText('19:00–22:00');
    const box = await zoom.boundingBox();
    const lastTrack = await page.locator('#timer-overview .timeline-track').last().boundingBox();
    expect(box.y - (lastTrack.y + lastTrack.height)).toBeGreaterThanOrEqual(12);
    expect(box.x + box.width).toBeLessThanOrEqual(390);
    await zoom.getByRole('button', { name: /Conflicting concert/ }).tap();
    await expect(zoom.getByRole('status')).toContainText('Conflicting concert (20:30–22:00)');
    await page.getByRole('button', { name: 'Zoom', exact: true }).tap();
    await expect(zoom).toBeHidden();
  });
});

for (const theme of matrixThemes) {
  test(`${theme} programme columns align across time ranges`, async ({ page, request }) => {
    await selectTheme(request, theme);
    const response = await request.get('/__test/ready');
    expect(response.ok()).toBeTruthy();
    const { urls } = await response.json();
    for (const width of [1440, 769, 390]) {
      await page.setViewportSize({ width, height: 1000 });
      for (const route of ['channels', 'playing']) {
        await openPage(page, urls[route]);
        const rows = await page.locator('.epg-item').evaluateAll((items, viewportWidth) => {
          const ranges = ['11:11-11:11', '20:48-23:59', '17:11-18:13', '19:13-20:14', '21:14-22:56'];
          items.forEach((item, index) => {
            item.querySelector('.epg-time time').textContent = ranges[index % ranges.length];
          });
          if (viewportWidth === 769) {
            items[0].querySelector('.epg-content h3').textContent =
              'A long programme title with several words that must wrap naturally without overlapping the time column or the action buttons';
          }
          return items.map(item => {
            const time = item.querySelector('.epg-time time');
            const content = item.querySelector('.epg-content');
            const title = content.querySelector('h3, h4');
            const timeBox = time.getBoundingClientRect();
            const contentBox = content.getBoundingClientRect();
            const titleBox = title.getBoundingClientRect();
            const range = document.createRange();
            range.selectNodeContents(time);
            const titleRange = document.createRange();
            titleRange.selectNodeContents(title);
            const titleLines = [...titleRange.getClientRects()];
            return {
              titleLeft: titleBox.left, contentLeft: contentBox.left,
              titleRight: titleBox.right, contentRight: contentBox.right,
              timeRight: timeBox.right, textRight: range.getBoundingClientRect().right,
              timeBottom: timeBox.bottom, contentTop: contentBox.top,
              titleTextRight: Math.max(...titleLines.map(line => line.right)),
              titleLines: titleLines.length,
            };
          });
        }, width);
        expect(rows.length, `${route} needs multiple programmes`).toBeGreaterThan(1);
        if (width > 768) {
          const lefts = rows.map(row => row.titleLeft);
          expect(Math.max(...lefts) - Math.min(...lefts), `${theme} ${route} title column`).toBeLessThanOrEqual(0.5);
          for (const row of rows) {
            expect(row.textRight, 'Time text must fit its reserved column').toBeLessThanOrEqual(row.timeRight + 0.5);
            expect(row.textRight, 'Time must not overlap the title').toBeLessThan(row.contentLeft);
            expect(row.titleRight, 'Title must fit the content column').toBeLessThanOrEqual(row.contentRight + 0.5);
            expect(row.titleTextRight, 'Title text must not overflow its column').toBeLessThanOrEqual(row.contentRight + 0.5);
          }
          if (width === 769) expect(rows[0].titleLines, 'Long titles must wrap at the desktop breakpoint').toBeGreaterThan(1);
        } else if (theme !== 'spaceship-2') {
          for (const row of rows) {
            expect(row.contentTop, 'Mobile content must remain below its time').toBeGreaterThanOrEqual(row.timeBottom);
          }
        }
      }
    }
  });
}

for (const width of [1440, 390]) {
  test(`Metal timer conflict indicators use semantic colors at ${width}px`, async ({ page }, testInfo) => {
    await page.setViewportSize({ width, height: 1000 });
    await openPage(page, '/timers?day=2026-10-17');
    for (const [state, color] of [
      ['collision:not(.conflict)', 'rgb(245, 158, 11)'],
      ['conflict', 'rgb(239, 68, 68)'],
    ]) {
      const items = page.locator(`.timer-item.${state}`);
      expect(await items.count()).toBeGreaterThan(0);
      for (const item of await items.all()) {
        for (const side of ['top', 'right', 'bottom', 'left']) {
          await expect(item).toHaveCSS(`border-${side}-color`, color);
        }
      }
    }
    for (const [state, border, background] of [
      ['collision', 'rgb(245, 158, 11)', 'rgba(245, 158, 11, 0.24)'],
      ['critical', 'rgb(239, 68, 68)', 'rgba(239, 68, 68, 0.24)'],
    ]) {
      const blocks = page.locator(`.timeline-block.${state}`);
      expect(await blocks.count()).toBeGreaterThan(0);
      for (const block of await blocks.all()) {
        await expect(block).toHaveCSS('border-left-color', border);
        await expect(block).toHaveCSS('background-color', background);
      }
    }
    await expect(page.locator('.timer-item.recording').first()).toHaveCSS('border-left-color', 'rgb(229, 231, 235)');
    await expect(page.locator('.timer-item.conflict .btn-danger').first()).toHaveCSS('background-color', 'rgb(229, 231, 235)');
    await page.screenshot({ path: testInfo.outputPath('metal-conflict-indicators.png'), fullPage: true });
  });
}

test('Watch TV keeps the remote buttons inside the panel on short desktops', async ({ page, request }) => {
  await selectTheme(request, 'crt-starfield-1');
  await page.setViewportSize({ width: 1280, height: 720 });
  await openPage(page, '/watch?interval=0&size=quarter');
  await assertWatchLayout(page);
});

test('Watch TV panels remain separate at every snapshot size', async ({ page, request }) => {
  for (const theme of ['metal-1', 'spaceship-2']) {
    await selectTheme(request, theme);
    for (const viewport of [{ width: 1440, height: 1000 }, { width: 390, height: 844 }]) {
      await page.setViewportSize(viewport);
      for (const size of ['full', 'half', 'quarter']) {
        await openPage(page, `/watch?interval=0&size=${size}`);
        await assertWatchLayout(page);
      }
    }
  }
});

test('viewer navigation omits administrator actions', async ({ browser, baseURL }) => {
  const context = await browser.newContext({
    baseURL,
    httpCredentials: { username: 'viewer', password: 'test-password' },
    extraHTTPHeaders: {
      Authorization: `Basic ${Buffer.from('viewer:test-password').toString('base64')}`,
    },
  });
  try {
    const failures = [];
    await routeResources(context, failures);
    const page = await context.newPage();
    await page.goto('/channels?day=2026-10-17');
    await page.getByLabel('Menu', { exact: true }).click();
    await expect(page.getByRole('link', { name: 'Jobs', exact: true })).toHaveCount(0);
    await expect(page.getByRole('link', { name: 'Recordings', exact: true })).toBeVisible();
    await expect(page.getByRole('button', { name: 'Record', exact: true })).toHaveCount(0);
    expect(failures).toEqual([]);
  } finally {
    await context.close();
  }
});

test('native controls and menu work without JavaScript', async ({ browser, baseURL }) => {
  const context = await browser.newContext({
    baseURL,
    javaScriptEnabled: false,
    httpCredentials: { username: 'admin', password: 'test-password' },
  });
  try {
    const failures = [];
    await routeResources(context, failures);
    const page = await context.newPage();
    await page.goto('/channels?day=2026-10-17');
    await expect(page.locator('select[name="channel"]')).toBeVisible();
    await page.getByLabel('Menu', { exact: true }).click();
    await expect(page.getByRole('link', { name: 'Channels', exact: true })).toBeVisible();
    expect(failures).toEqual([]);
  } finally {
    await context.close();
  }
});
