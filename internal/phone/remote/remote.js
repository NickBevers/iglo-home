const keys = new Map([
  ["ArrowUp", "up"], ["ArrowDown", "down"], ["ArrowLeft", "left"], ["ArrowRight", "right"],
  ["Enter", "ok"], ["Escape", "back"], ["Backspace", "back"], ["Home", "home"], ["ContextMenu", "menu"],
  [" ", "play-pause"], ["MediaPlayPause", "play-pause"], ["MediaStop", "stop"],
  ["MediaTrackPrevious", "previous"], ["MediaTrackNext", "next"],
]);

export function setupRemote(view, request) {
  const form = view.querySelector("form");
  const field = view.querySelector("#tv-text");
  const feedback = view.querySelector("#remote-feedback");
  let enabled = false;
  let pending = 0;
  let sequence = Promise.resolve();

  function send(kind, text = "", repeat = false) {
    if (!enabled) return Promise.resolve(false);
    if (pending >= 12) {
      feedback.textContent = "TV is busy. Try again.";
      return Promise.resolve(false);
    }
    pending++;
    let sent = false;
    sequence = sequence.then(async () => {
      if (!enabled) return;
      feedback.textContent = "";
      try {
        await request("api/action", { kind, text, repeat });
        sent = true;
      } catch (error) {
        feedback.textContent = error.message;
      }
    }).finally(() => pending--);
    return sequence.then(() => sent);
  }

  view.addEventListener("click", event => {
    const button = event.target.closest("button[data-action]");
    if (button && !button.disabled) send(button.dataset.action);
  });

  form.addEventListener("submit", async event => {
    event.preventDefault();
    const text = field.value;
    if (text.trim() && await send("text", text)) {
      if (field.value === text) field.value = "";
      feedback.textContent = "Text sent to the TV.";
    }
  });

  document.addEventListener("keydown", event => {
    if (view.hidden || !enabled || event.isComposing || event.altKey || event.ctrlKey || event.metaKey ||
        event.target.closest?.("input, textarea, [contenteditable]")) return;
    if ((event.key === "Enter" || event.key === " ") && event.target.closest?.("button")) return;
    if (event.repeat && !event.key.startsWith("Arrow")) return;
    const action = keys.get(event.key);
    if (!action) return;
    event.preventDefault();
    send(action, "", event.repeat);
  });

  return available => {
    enabled = available;
    for (const control of view.querySelectorAll("button, input")) control.disabled = !available;
    feedback.textContent = available ? "" : "TV remote is unavailable.";
  };
}
