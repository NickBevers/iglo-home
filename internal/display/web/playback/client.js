(() => {
  const panel = document.createElement("section");
  panel.className = "browser-playback";
  panel.hidden = true;
  panel.innerHTML = `
    <video playsinline></video>
    <div class="playback-chrome" hidden>
      <button class="playback-back" type="button">← Back</button>
      <div class="playback-gradient"></div>
      <div class="playback-line"><strong></strong><time></time><span></span></div>
      <button class="playback-track" type="button" aria-label="Seek">
        <span class="playback-progress"></span><span class="playback-thumb"></span>
      </button>
    </div>
    <button class="playback-toggle" type="button" aria-label="Play" hidden></button>`;
  document.body.append(panel);
  const title = panel.querySelector("strong");
  const elapsed = panel.querySelector("time");
  const status = panel.querySelector(".playback-line span");
  const chrome = panel.querySelector(".playback-chrome");
  const track = panel.querySelector(".playback-track");
  const progress = panel.querySelector(".playback-progress");
  const thumb = panel.querySelector(".playback-thumb");
  const toggle = panel.querySelector(".playback-toggle");
  const back = panel.querySelector(".playback-back");
  const video = panel.querySelector("video");
  const tabQuery = "?tab=" + crypto.randomUUID();

  let active = null;
  let streamStart = 0;
  let events = Promise.resolve();
  let lastPositionEvent = 0;
  let checking = false;
  let hideTimer;
  let feedbackTimer;
  let seekTimer;
  let pendingSeek;
  let waitingForSeek = false;

  function report(kind, keepalive = false) {
    if (!active) return;
    const url = "/media/events/" + encodeURIComponent(active.id) + tabQuery;
    const position = streamStart + (Number.isFinite(video.currentTime) ? video.currentTime : 0);
    const send = () => fetch(url, {
      method: "POST",
      headers: { "X-Iglo-Request": "1", "Content-Type": "application/json" },
      body: JSON.stringify({ kind, position }),
      keepalive,
    }).catch(() => {});
    if (keepalive) void send();
    else events = events.then(send);
  }

  function clock(position) {
    const seconds = Math.max(0, Math.floor(position));
    const minutes = Math.floor(seconds / 60);
    const two = n => String(n).padStart(2, "0");
    return minutes >= 60
      ? Math.floor(minutes / 60) + ":" + two(minutes % 60) + ":" + two(seconds % 60)
      : minutes + ":" + two(seconds % 60);
  }

  function paint() {
    if (!active) return;
    const position = (pendingSeek?.to ?? (streamStart + video.currentTime)) - active.from;
    const duration = active.duration;
    elapsed.textContent = clock(position) + (duration ? " / " + clock(duration) : "");
    status.textContent = pendingSeek ? (pendingSeek.jump > 0 ? "+" : "−") + clock(Math.abs(pendingSeek.jump)) : video.paused ? "Paused" : "";
    const percentage = (duration ? Math.max(0, Math.min(1, position / duration)) : 0) * 100 + "%";
    progress.style.width = percentage;
    thumb.style.left = percentage;
    track.disabled = !duration;
    toggle.dataset.paused = String(video.paused);
    toggle.setAttribute("aria-label", video.paused ? "Play" : "Pause");
  }

  function reveal() {
    if (!active) return;
    chrome.hidden = false;
    paint();
    clearTimeout(hideTimer);
    hideTimer = setTimeout(() => {
      if (!video.paused && !pendingSeek) chrome.hidden = true;
    }, 4000);
  }

  function feedback() {
    toggle.hidden = false;
    reveal();
    clearTimeout(feedbackTimer);
    feedbackTimer = setTimeout(() => { toggle.hidden = !video.paused; }, 900);
  }

  function openStream(position, autoplay) {
    streamStart = position;
    video.src = "/media/video/" + encodeURIComponent(active.id) + tabQuery + "&start=" + position;
    if (autoplay) {
      video.play().catch(() => { toggle.hidden = false; paint(); });
    }
  }

  function seek(position) {
    if (!active) return;
    const playing = !video.paused;
    report("seek");
    waitingForSeek = true;
    pendingSeek = null;
    clearTimeout(seekTimer);
    openStream(position, playing);
    reveal();
  }

  function queueSeek(direction) {
    if (!active) return;
    if (pendingSeek?.direction !== direction) {
      pendingSeek = { direction, from: streamStart + video.currentTime, taps: 0 };
    }
    const taps = ++pendingSeek.taps;
    const steps = [0, 10, 30, 60];
    pendingSeek.jump = direction * (steps[taps] ?? (taps - 2) * 60);
    pendingSeek.to = Math.min(active.duration ? active.from + Math.max(0, active.duration - 1) : Infinity,
      Math.max(active.from, pendingSeek.from + pendingSeek.jump));
    reveal();
    clearTimeout(seekTimer);
    seekTimer = setTimeout(() => seek(pendingSeek.to), 750);
  }

  function show(state) {
    if ((state?.id ?? null) === (active?.id ?? null)) return;
    active = null;
    waitingForSeek = false;
    pendingSeek = null;
    clearTimeout(seekTimer);
    clearTimeout(hideTimer);
    clearTimeout(feedbackTimer);
    video.pause();
    video.removeAttribute("src");
    video.load();
    panel.hidden = !state;
    toggle.hidden = true;
    if (!state) return;
    active = state;
    title.textContent = state.title || "Video";
    lastPositionEvent = 0;
    openStream(state.start, true);
    reveal();
  }

  async function check() {
    if (checking) return;
    checking = true;
    try {
      const response = await fetch("/media/state" + tabQuery, { cache: "no-store" });
      if (response.status === 404) {
        clearInterval(poll);
        return;
      }
      if (response.status === 204) show(null);
      else if (response.ok && (active || !document.hidden)) show(await response.json());
    } catch {
      show(null);
    } finally {
      checking = false;
    }
  }

  function playPause() {
    if (video.paused) video.play().catch(() => { toggle.hidden = false; });
    else video.pause();
  }

  video.addEventListener("loadeddata", () => {
    if (waitingForSeek) {
      waitingForSeek = false;
      report("seeked");
    }
    paint();
  });
  video.addEventListener("playing", () => { report("playing"); feedback(); });
  video.addEventListener("pause", () => { if (active && !waitingForSeek) { report("pause"); feedback(); } });
  video.addEventListener("ended", () => report("ended"));
  video.addEventListener("error", () => report("error"));
  video.addEventListener("timeupdate", () => {
    if (waitingForSeek) return;
    const now = performance.now();
    if (now - lastPositionEvent >= 1000) {
      lastPositionEvent = now;
      report("position");
      paint();
    }
  });
  back.addEventListener("click", () => report("back"));
  toggle.addEventListener("click", playPause);
  video.addEventListener("click", playPause);
  panel.addEventListener("pointermove", reveal);
  track.addEventListener("click", event => {
    if (!active?.duration) return;
    const bounds = track.getBoundingClientRect();
    const fraction = Math.max(0, Math.min(1, (event.clientX - bounds.left) / bounds.width));
    seek(active.from + Math.min(Math.max(0, active.duration - 1), fraction * active.duration));
  });
  window.addEventListener("pagehide", () => report("back", true));
  window.addEventListener("keydown", (event) => {
    if (!active || event.altKey || event.ctrlKey || event.metaKey || event.repeat) return;
    switch (event.key) {
      case "Escape":
      case "Backspace":
        report("back");
        break;
      case "Enter":
      case " ":
        if (event.target === back) report("back");
        else playPause();
        break;
      case "ArrowUp":
        reveal();
        break;
      case "ArrowDown":
        chrome.hidden = true;
        break;
      case "ArrowLeft":
      case "ArrowRight":
        queueSeek(event.key === "ArrowRight" ? 1 : -1);
        break;
      default:
        return;
    }
    event.preventDefault();
    event.stopImmediatePropagation();
  }, true);

  const poll = setInterval(check, 350);
  void check();
})();
