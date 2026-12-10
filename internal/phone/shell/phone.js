import { setupRemote } from "../remote/remote.js";

const musicLink = document.querySelector("#open-music");
const remote = document.querySelector("#remote");
const connection = document.querySelector("#connection");
const reconnect = document.querySelector("#reconnect");
const unlock = document.querySelector("#unlock");
const keyField = document.querySelector("#access-key");

let accessKey = "";
let authenticated = false;

async function request(path, payload) {
  const headers = {};
  if (accessKey) headers.Authorization = "Bearer " + accessKey;
  if (payload !== undefined) {
    headers["Content-Type"] = "application/json";
    headers["X-Iglo-Request"] = "1";
  }
  let response;
  try {
    response = await fetch(new URL(path, document.baseURI), {
      method: payload === undefined ? "GET" : "POST",
      body: payload === undefined ? undefined : JSON.stringify(payload),
      headers,
    });
  } catch {
    throw new Error("Could not reach the TV.");
  }
  if (response.status === 401) {
    const enteredKey = accessKey !== "";
    authenticated = false;
    accessKey = "";
    setRemoteAvailable(false);
    showControls();
    unlock.hidden = false;
    throw new Error(enteredKey ? "That phone access key did not match." : "Enter the phone access key.");
  }
  if (response.status === 204) return;
  const data = await response.json().catch(() => null);
  if (!response.ok || data === null) throw new Error(data?.error || "TV request failed.");
  return data;
}

const setRemoteAvailable = setupRemote(remote, request);
function showControls() {
  remote.hidden = !authenticated;
  if (musicLink) musicLink.hidden = !authenticated;
}

async function connect() {
  reconnect.hidden = true;
  try {
    const info = await request("api/info");
    authenticated = true;
    setRemoteAvailable(info.remote);
    unlock.hidden = true;
    connection.textContent = "";
    keyField.value = "";
    showControls();
  } catch (error) {
    connection.textContent = error.message;
    reconnect.hidden = !unlock.hidden;
  }
}

reconnect.addEventListener("click", connect);

unlock.addEventListener("submit", async event => {
  event.preventDefault();
  const button = unlock.querySelector("button");
  button.disabled = true;
  accessKey = keyField.value;
  await connect();
  button.disabled = false;
});

connect();
