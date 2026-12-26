(() => {
    const overview = document.getElementById('timer-overview');
    if (!overview) return;

    const tracks = [...overview.querySelectorAll('.timeline-track')];
    for (const block of overview.querySelectorAll('.timeline-block')) {
        block.style.left = `${block.dataset.leftPct}%`;
        block.style.width = `${block.dataset.widthPct}%`;
    }

    const toggle = document.getElementById('timer-zoom-toggle');
    if (!toggle) return;

    const day = 24 * 60;
    const duration = 3 * 60;
    const step = 15;
    const lastStart = day - duration;
    const zoom = document.getElementById('timer-zoom');
    const range = document.getElementById('timer-zoom-range');
    const timerInfo = document.getElementById('timer-zoom-timer');
    const lens = overview.querySelector('.timer-lens');
    const hours = overview.querySelector('.timeline-hours');
    const grid = zoom.querySelector('.timer-zoom-grid');
    const zoomHours = grid.querySelector('.timer-zoom-hours');
    lens.setAttribute('aria-valuemax', String(lastStart));

    const ticks = Array.from({ length: 7 }, (_, index) => {
        const tick = document.createElement('span');
        tick.style.left = `${index / 6 * 100}%`;
        zoomHours.append(tick);
        return tick;
    });

    const blocks = tracks.flatMap((sourceTrack) => {
        const channel = sourceTrack.previousElementSibling.cloneNode(true);
        const track = sourceTrack.cloneNode(false);
        const laneEnds = [];
        const timers = [];
        for (const source of sourceTrack.children) {
            const start = Number(source.dataset.startMinute);
            const stop = Number(source.dataset.stopMinute);
            if (!Number.isFinite(start) || !Number.isFinite(stop) || start >= stop) {
                console.error('Invalid timer timeline interval', source);
                continue;
            }
            let lane = laneEnds.findIndex((end) => end <= start);
            if (lane === -1) lane = laneEnds.length;
            laneEnds[lane] = stop;

            const button = document.createElement('button');
            button.type = 'button';
            button.className = source.className;
            button.append(source.firstElementChild.cloneNode(true));
            button.style.setProperty('--timer-lane', lane);
            const label = `${channel.textContent}: ${button.textContent} (${source.dataset.timeLabel})`;
            const showTimer = () => { timerInfo.textContent = button.getAttribute('aria-label'); };
            button.addEventListener('focus', showTimer);
            button.addEventListener('click', showTimer);
            track.append(button);
            timers.push({ start, stop, label, button });
        }
        track.style.setProperty('--timer-lanes', Math.max(1, laneEnds.length));
        grid.append(channel, track);
        return timers;
    });
    if (!blocks.length) return;

    const snap = (minute) => Math.min(lastStart, Math.max(0, Math.round(minute / step) * step));
    const format = (minute) => [Math.floor(minute / 60), minute % 60]
        .map((value) => String(value).padStart(2, '0')).join(':');

    let start = snap(Math.min(...blocks.map((block) => Math.max(0, block.start))));
    let drag = null;

    function show(minute) {
        if (!zoom.hidden && start === minute) return;
        start = minute;
        const end = start + duration;
        const label = `${format(start)}\u2013${format(end)}`;
        lens.setAttribute('aria-valuenow', String(start));
        lens.setAttribute('aria-valuetext', label);
        range.textContent = label;
        lens.style.setProperty('--timer-lens-start', `${start / day * 100}%`);
        lens.style.width = `${duration / day * 100}%`;
        ticks.forEach((tick, index) => { tick.textContent = format(start + index * 30); });
        timerInfo.textContent = '';

        for (const block of blocks) {
            const from = Math.max(start, block.start);
            const to = Math.min(end, block.stop);
            block.button.hidden = to <= from;
            if (block.button.hidden) continue;
            block.button.style.left = `${(from - start) / duration * 100}%`;
            block.button.style.width = `${(to - from) / duration * 100}%`;
            const clipsStart = block.start < start;
            const clipsEnd = block.stop > end;
            block.button.classList.toggle('continues-before', clipsStart);
            block.button.classList.toggle('continues-after', clipsEnd);
            const continuation = clipsStart && clipsEnd ? ', continues before and after this window'
                : clipsStart ? ', continues before this window' : clipsEnd ? ', continues after this window' : '';
            block.button.setAttribute('aria-label', block.label + continuation);
        }
        zoom.hidden = false;
        lens.hidden = false;
        toggle.setAttribute('aria-expanded', 'true');
    }

    function dismiss() {
        const restoreFocus = document.activeElement === lens || zoom.contains(document.activeElement);
        if (drag && lens.hasPointerCapture(drag.pointerId)) lens.releasePointerCapture(drag.pointerId);
        drag = null;
        lens.classList.remove('is-dragging');
        zoom.hidden = true;
        lens.hidden = true;
        toggle.setAttribute('aria-expanded', 'false');
        if (restoreFocus) toggle.focus();
    }

    function pointerMinute(clientX) {
        const bounds = hours.getBoundingClientRect();
        return (clientX - bounds.left) / bounds.width * day;
    }

    overview.addEventListener('click', (event) => {
        if (zoom.hidden || !event.target.closest('.timer-overview-hit-area, .timeline-hours, .timeline-track')) return;
        show(snap(pointerMinute(event.clientX) - duration / 2));
    });
    lens.addEventListener('pointerdown', (event) => {
        if (event.button !== 0 || drag) return;
        event.preventDefault();
        drag = { pointerId: event.pointerId, offset: pointerMinute(event.clientX) - start };
        lens.setPointerCapture(event.pointerId);
        lens.classList.add('is-dragging');
        lens.focus({ preventScroll: true });
    });
    lens.addEventListener('pointermove', (event) => {
        if (drag?.pointerId === event.pointerId) show(snap(pointerMinute(event.clientX) - drag.offset));
    });
    lens.addEventListener('lostpointercapture', (event) => {
        if (drag?.pointerId !== event.pointerId) return;
        drag = null;
        lens.classList.remove('is-dragging');
    });
    lens.addEventListener('keydown', (event) => {
        let minute;
        switch (event.key) {
            case 'ArrowLeft':
            case 'ArrowDown':
                minute = start - step;
                break;
            case 'ArrowRight':
            case 'ArrowUp':
                minute = start + step;
                break;
            case 'Home':
                minute = 0;
                break;
            case 'End':
                minute = lastStart;
                break;
            default:
                return;
        }
        event.preventDefault();
        show(snap(minute));
    });
    toggle.addEventListener('click', () => {
        if (!zoom.hidden) {
            dismiss();
        } else {
            show(start);
            lens.focus({ preventScroll: true });
        }
    });
    document.addEventListener('keydown', (event) => {
        if (event.key === 'Escape' && !zoom.hidden && !event.defaultPrevented) dismiss();
    });
    toggle.hidden = false;
})();
