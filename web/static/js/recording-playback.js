(() => {
    let video = document.getElementById('recording-playback-video');
    const status = document.getElementById('recording-playback-status');
    const timeline = document.getElementById('recording-playback-timeline');
    const position = document.getElementById('recording-playback-position');
    const timeLabel = document.getElementById('recording-playback-time');
    const base = video.dataset.playbackUrl;
    const controller = new AbortController();
    let player;
    let timer;
    let attached = false;
    let encoding = true;
    let returning = false;
    let released = false;
    let switching = false;
    let previewing = false;
    let revision = 0;
    let duration = 0;
    let offset = 0;
    let mediaStart = 0;
    let seekMessage = '';
    let resumeAfterSeek;

    function detach() {
        attached = false;
        if (player) {
            player.destroy();
            player = undefined;
        }
        if (video.hasAttribute('src')) {
            video.removeAttribute('src');
            video.load();
        }
    }

    function stop() {
        if (controller.signal.aborted) return;
        controller.abort();
        clearTimeout(timer);
        position.disabled = true;
        detach();
    }

    function fail(message) {
        status.textContent = message;
        stop();
    }

    function attach(version) {
        const playlist = `${version ? `${base}/media/${version}` : base}/index.m3u8`;
        mediaStart = 0;
        if (resumeAfterSeek !== undefined) {
            video.autoplay = resumeAfterSeek;
            resumeAfterSeek = undefined;
        }
        if (window.Hls?.isSupported()) {
            player = new Hls({ startPosition: 0, lowLatencyMode: false });
            player.on(Hls.Events.ERROR, (_, data) => {
                if (data.fatal && !switching) fail('Could not play this recording. Go back and try again.');
            });
            player.loadSource(playlist);
            player.attachMedia(video);
        } else if (video.canPlayType('application/vnd.apple.mpegurl')) {
            video.addEventListener('loadedmetadata', () => {
                if (video.seekable.length > 0) {
                    mediaStart = video.seekable.start(0);
                    video.currentTime = mediaStart;
                }
            }, { once: true });
            video.src = playlist;
        } else {
            fail('This browser does not support HLS playback.');
        }
    }

    function clock(seconds) {
        const value = Math.max(0, Math.floor(seconds));
        const hours = Math.floor(value / 3600);
        const minutes = Math.floor(value / 60) % 60;
        const remainder = String(value % 60).padStart(2, '0');
        return hours > 0 ? `${hours}:${String(minutes).padStart(2, '0')}:${remainder}` : `${minutes}:${remainder}`;
    }

    function showPosition(seconds) {
        position.value = Math.floor(seconds);
        const text = `${clock(seconds)} / ${clock(duration)}`;
        timeLabel.textContent = text;
        position.setAttribute('aria-valuetext', text);
    }

    async function seek() {
        previewing = false;
        const target = position.valueAsNumber;
        const local = target - offset + mediaStart;
        for (let i = 0; i < video.seekable.length; i++) {
            if (local >= video.seekable.start(i) && local < video.seekable.end(i)) {
                video.currentTime = local;
                return;
            }
        }
        switching = true;
        revision++;
        clearTimeout(timer);
        position.disabled = true;
        seekMessage = '';
        status.textContent = `Preparing playback at ${clock(target)}…`;
        try {
            const response = await fetch(`${base}/seek`, {
                method: 'POST',
                body: new URLSearchParams({ position: target }),
                signal: controller.signal,
            });
            if (response.status === 404) {
                fail('This playback session expired. Go back and select Play again.');
                return;
            }
            if (!response.ok) {
                seekMessage = response.status === 503
                    ? 'Playback is busy. Try seeking again in a moment.'
                    : 'Could not seek to that position.';
                showPosition(offset + video.currentTime - mediaStart);
            } else {
                encoding = true;
                resumeAfterSeek = !video.paused;
                detach();
                offset = target;
            }
        } catch (error) {
            if (controller.signal.aborted) return;
            fail('Could not request the seek. Go back and try again.');
            return;
        } finally {
            switching = false;
        }
        if (!controller.signal.aborted) poll();
    }

    async function poll() {
        const requestedRevision = revision;
        try {
            const response = await fetch(`${base}/status`, { signal: controller.signal });
            if (requestedRevision !== revision || controller.signal.aborted) return;
            if (response.status === 404) {
                fail('This playback session expired. Go back and select Play again.');
                return;
            }
            if (!response.ok) throw new Error(`Playback status: HTTP ${response.status}`);
            const { state, audioOnly, duration: total = 0, offset: start = 0, version } = await response.json();
            if (requestedRevision !== revision || controller.signal.aborted) return;
            encoding = state !== 'complete' && state !== 'failed';
            duration = total;
            offset = start;
            if (state === 'failed') {
                if (!attached) video.hidden = true;
                fail('The server could not prepare this recording. Check the server logs.');
                return;
            }
            timeline.hidden = !duration || (!audioOnly && state === 'complete' && !offset);
            position.disabled = state === 'preparing';
            if (!timeline.hidden) {
                position.max = Math.max(0, Math.ceil(duration) - 1);
                if (!previewing) showPosition(offset + (attached ? video.currentTime - mediaStart : 0));
            }
            if (state === 'playable' || state === 'complete') {
                status.textContent = seekMessage || (!timeline.hidden
                    ? 'Use Recording position to jump ahead.'
                    : state === 'complete'
                    ? 'Ready. You can seek through the full recording.'
                    : 'Preparing the rest of the recording. You can seek within the portion ready so far.');
                if (!attached) {
                    attached = true;
                    if (audioOnly && !(video instanceof HTMLAudioElement)) {
                        const audio = document.createElement('audio');
                        audio.controls = true;
                        audio.autoplay = true;
                        audio.setAttribute('aria-label', video.getAttribute('aria-label'));
                        audio.addEventListener('error', onMediaError);
                        audio.addEventListener('timeupdate', onTimeUpdate);
                        video.replaceWith(audio);
                        video = audio;
                    }
                    attach(version);
                }
            }
            if (state !== 'complete' && !controller.signal.aborted) timer = setTimeout(poll, 1000);
        } catch (error) {
            if (requestedRevision === revision && !controller.signal.aborted) {
                fail('Could not check playback status. Go back and try again.');
            }
        }
    }

    function onMediaError() {
        if (!controller.signal.aborted && !switching) {
            console.warn('Recording media error:', video.error?.message);
            fail('Could not play this recording. Go back and try again.');
        }
    }

    position.addEventListener('input', () => {
        previewing = true;
        showPosition(position.valueAsNumber);
    });
    position.addEventListener('change', seek);
    function onTimeUpdate() {
        if (attached && !timeline.hidden && !previewing && !switching) {
            showPosition(offset + video.currentTime - mediaStart);
        }
    }
    video.addEventListener('timeupdate', onTimeUpdate);
    video.addEventListener('error', onMediaError);
    document.getElementById('recording-playback-return').addEventListener('submit', () => {
        returning = true;
        stop();
    });
    window.addEventListener('pagehide', event => {
        if ((encoding || switching) && !returning) {
            released = true;
            fetch(`${base}/stop?background=1`, { method: 'POST', keepalive: true })
                .then(response => {
                    if (!response.ok) console.warn('Could not release playback:', response.status);
                })
                .catch(error => console.warn('Could not release playback:', error));
        }
        if (!event.persisted || returning || released) stop();
    });
    window.addEventListener('pageshow', event => {
        if (event.persisted && (returning || released)) {
            fail('Playback stopped. Go back and select Play again.');
        }
    });
    poll();
})();
