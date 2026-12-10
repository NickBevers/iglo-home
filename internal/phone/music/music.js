function time(seconds) {
  const whole = Math.floor(seconds || 0);
  return Math.floor(whole / 60) + ":" + String(whole % 60).padStart(2, "0");
}

export function setupMusic(view, request) {
  const title = view.querySelector("#track-title");
  const artist = view.querySelector("#track-artist");
  const timing = view.querySelector("#track-time");
  const progress = view.querySelector("#track-progress");
  const elapsed = view.querySelector("#elapsed");
  const duration = view.querySelector("#duration");
  const controls = view.querySelector("#music-actions");
  const feedback = view.querySelector("#music-feedback");
  const queue = view.querySelector("#queue");
  const items = view.querySelector("#queue-items");

  let available = false;
  let commands = false;
  let active = false;
  let reading = false;
  let repeatRead = false;
  let sending = false;
  let timer = null;
  let queueKey = "";

  function render(state) {
    const track = state.track;
    title.textContent = track ? track.title || "Untitled track" : "Nothing playing";
    artist.textContent = track ? [track.artist, track.album].filter(Boolean).join(" · ") : "";
    timing.hidden = !track?.duration;
    if (!timing.hidden) {
      progress.max = track.duration;
      progress.value = Math.min(track.duration, state.position);
      elapsed.textContent = time(progress.value);
      duration.textContent = time(track.duration);
    }
    const playButton = controls.querySelector('[data-action="play-pause"]');
    playButton.textContent = state.state === "playing" ? "Pause" : "Play";

    const key = JSON.stringify([state.queue, state.index]);
    if (key !== queueKey) {
      queueKey = key;
      queue.hidden = state.queue.length === 0;
      const rows = document.createDocumentFragment();
      state.queue.forEach((track, i) => {
        const row = document.createElement("li");
        row.textContent = track.title || "Untitled track";
        if (i === state.index) row.setAttribute("aria-current", "true");
        if (track.artist) {
          const label = document.createElement("span");
          label.textContent = track.artist;
          row.append(label);
        }
        rows.append(row);
      });
      items.replaceChildren(rows);
    }
  }

  function enableControls() {
    controls.hidden = !commands;
    for (const button of controls.querySelectorAll("button")) button.disabled = sending;
  }

  async function refresh() {
    if (!active || !available || document.hidden) return;
    if (reading) {
      repeatRead = true;
      return;
    }
    reading = true;
    try {
      const state = await request("api/music");
      if (active) {
        feedback.textContent = "";
        render(state);
      }
    } catch (error) {
      if (active) feedback.textContent = error.message;
    } finally {
      reading = false;
      if (repeatRead) {
        repeatRead = false;
        refresh();
      }
    }
  }

  controls.addEventListener("click", async event => {
    const button = event.target.closest("button[data-action]");
    if (!button || sending || !commands) return;
    sending = true;
    enableControls();
    try {
      await request("api/music/action", { kind: button.dataset.action });
      refresh();
    } catch (error) {
      feedback.textContent = error.message;
    } finally {
      sending = false;
      enableControls();
    }
  });
  document.addEventListener("visibilitychange", () => {
    if (!document.hidden) refresh();
  });

  return {
    configure(info) {
      available = info.music;
      commands = info.player;
      enableControls();
      if (!available) feedback.textContent = "Music service is unavailable.";
    },
    show(visible) {
      active = visible;
      clearInterval(timer);
      timer = null;
      if (active && available) {
        refresh();
        timer = setInterval(refresh, 5000);
      }
    },
  };
}
