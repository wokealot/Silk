"use strict";

const params = new URLSearchParams(location.search);
if (params.get("t")) {
  sessionStorage.setItem("silk-token", params.get("t"));
  history.replaceState(null, "", location.pathname + location.hash);
}
const token = sessionStorage.getItem("silk-token") || "";

const $ = (id) => document.getElementById(id);

const state = { app: null, items: new Map(), logLines: 0, runId: null, frame: 0 };

const typeWords = { Animation: "animations", Sound: "sounds", Mesh: "meshes", Image: "images" };
const stateWords = {
  Queued: "Queued",
  Info: "Reading info",
  Locate: "Finding a download",
  Download: "Downloading",
  Upload: "Uploading",
  Processing: "Processing on Roblox",
};
const active = new Set(["Info", "Locate", "Download", "Upload", "Processing"]);

async function api(path, options = {}) {
  const res = await fetch(path, {
    ...options,
    headers: { "X-Silk-Token": token, "Content-Type": "application/json", ...(options.headers || {}) },
  });
  if (res.status === 204) return null;
  const body = await res.json().catch(() => null);
  if (!res.ok) throw new Error((body && body.error) || `Request failed (${res.status})`);
  return body;
}

function post(path, body) {
  return api(path, { method: "POST", body: body ? JSON.stringify(body) : undefined });
}

function el(tag, attrs = {}, ...children) {
  const node = document.createElement(tag);
  for (const [k, v] of Object.entries(attrs)) {
    if (k === "class") node.className = v;
    else if (k.startsWith("on")) node.addEventListener(k.slice(2), v);
    else node.setAttribute(k, v);
  }
  for (const c of children) node.append(c);
  return node;
}

function elapsed(since, until) {
  const end = until && !until.startsWith("0001") ? new Date(until).getTime() : Date.now();
  const s = Math.max(0, Math.floor((end - new Date(since).getTime()) / 1000));
  const m = Math.floor(s / 60);
  const h = Math.floor(m / 60);
  if (h) return `${h}h ${m % 60}m`;
  if (m) return `${m}m ${s % 60}s`;
  return `${s}s`;
}

function secondsUntil(t) {
  if (!t || t.startsWith("0001")) return 0;
  return Math.ceil((new Date(t).getTime() - Date.now()) / 1000);
}

function schedule() {
  if (state.frame) return;
  state.frame = requestAnimationFrame(() => {
    state.frame = 0;
    renderRun();
  });
}

function setView() {
  const view = (location.hash || "#run").slice(1);
  for (const v of ["run", "history", "setup", "settings"]) {
    const link = document.querySelector(`[data-view="${v}"]`);
    $(`view-${v}`).hidden = v !== view;
    if (v === view) link.setAttribute("aria-current", "page");
    else link.removeAttribute("aria-current");
  }
  if (view === "history") loadHistory();
}

function renderWho() {
  const a = state.app;
  const who = $("who");
  who.replaceChildren();
  if (!a) return;
  const text = el("div", { class: "who-text" });
  if (a.user && a.user.id) {
    who.append(a.avatar ? el("img", { src: a.avatar, alt: "" }) : el("img", { alt: "" }));
    text.append(el("b", {}, a.user.displayName || a.user.name), `@${a.user.name}`);
  } else {
    text.append("Not signed in");
  }
  if (a.quota) text.append(el("br"), `Audio ${a.quota.used} of ${a.quota.limit}`);
  who.append(text);
}

function setupSteps() {
  const a = state.app;
  return {
    cookie: !!(a && a.user && a.user.id),
    key: !!(a && a.userKey),
    plugin: !!(a && (a.pluginSeen || a.pluginInstalled)),
  };
}

function ready() {
  const s = setupSteps();
  return s.cookie && s.key;
}

function renderBanner(run) {
  const banner = $("banner");
  if (!run || run.state !== "Paused") {
    banner.hidden = true;
    return;
  }
  const needsSettings = /cookie|API key/i.test(run.reason || "");
  banner.replaceChildren(
    el("span", {}, `Paused: ${run.reason || "paused"}`),
    needsSettings
      ? el("button", { class: "small", onclick: () => (location.hash = "#settings") }, "Open settings")
      : el("button", { class: "small", onclick: () => post("/api/run/resume") }, "Resume"),
  );
  banner.hidden = false;
}

function renderRun() {
  const a = state.app;
  const run = a && a.run;
  renderBanner(run);
  $("run-empty").hidden = !!run;
  $("run-live").hidden = !run;
  $("setup-hint").hidden = !state.app || ready();
  if (!run) return;

  const finished = run.state === "Finished" || run.state === "Cancelled";
  const handled = run.done + run.failed + run.skipped;
  const word = typeWords[run.assetType] || "assets";
  $("run-title").textContent = finished
    ? run.state === "Cancelled" ? `Cancelled reuploading ${word}` : `Reuploaded ${word}`
    : `Reuploading ${word}`;
  $("run-sub").textContent = finished ? `Took ${elapsed(run.started, run.ended)}. Studio swaps the new ids in as it receives them.` : `Running for ${elapsed(run.started)}`;

  $("count-done").textContent = handled;
  $("count-total").textContent = run.total;
  $("t-done").textContent = run.done;
  $("t-failed").textContent = run.failed;
  $("t-skipped").textContent = run.skipped;

  const pct = run.total ? (handled / run.total) * 100 : 0;
  $("thread-fill").style.width = `${pct}%`;
  $("thread").classList.toggle("moving", !finished && run.state !== "Paused");
  $("thread").setAttribute("aria-valuemax", run.total);
  $("thread").setAttribute("aria-valuenow", handled);

  $("btn-pause").hidden = finished;
  $("btn-cancel").hidden = finished;
  $("btn-pause").textContent = run.state === "Paused" ? "Resume" : "Pause";

  const items = [...state.items.values()];
  let longestWait = 0;
  const flying = items.filter((i) => {
    const wait = secondsUntil(i.waitUntil);
    if (wait > 0 && !["Done", "Failed", "Skipped"].includes(i.state)) longestWait = Math.max(longestWait, wait);
    return active.has(i.state);
  });

  const pill = $("rate-pill");
  pill.hidden = longestWait <= 0 || finished;
  pill.textContent = `Rate limited, resumes in ${longestWait}s`;

  const list = $("flight");
  list.replaceChildren(
    ...flying.slice(0, 14).map((i) => {
      const wait = secondsUntil(i.waitUntil);
      const label = wait > 0 ? `Waiting ${wait}s` : stateWords[i.state] || i.state;
      return el(
        "li",
        { class: wait > 0 ? "waiting" : "" },
        el("span", { class: "name", title: `${i.name} (${i.id})` }, i.name),
        el("span", { class: `state${wait > 0 ? " wait" : ""}` }, label),
        el("button", { class: "ghost small", onclick: () => post("/api/run/skip", { id: i.id }), "aria-label": `Skip ${i.name}` }, "Skip"),
      );
    }),
  );
  $("flight-empty").hidden = flying.length > 0 || finished;
  const waiting = items.filter((i) => i.state === "Queued").length;
  $("queued").textContent = waiting && !finished ? `${waiting} waiting` : "";

  const failed = items.filter((i) => i.state === "Failed");
  $("failures").hidden = failed.length === 0;
  $("fail-count").textContent = failed.length;
  $("fail-list").replaceChildren(
    ...failed.map((i) => el("li", {}, el("span", {}, `${i.name} (${i.id})`), el("span", {}, i.reason || ""))),
  );
}

function clock() {
  return new Date().toLocaleTimeString(undefined, { hour: "2-digit", minute: "2-digit", second: "2-digit", hour12: false });
}

function logRow(ev) {
  const level = ev.level || "info";
  const icons = { success: "✓", error: "✕", warn: "!", info: "·" };
  const row = el("div", { class: `row ${level}` }, el("span", { class: "time" }, clock()), el("span", { class: "icon" }, icons[level] || "·"));
  const it = ev.item;
  if (!it) {
    row.append(el("span", { class: "detail message" }, ev.log));
    return row;
  }
  row.append(el("span", { class: "name", title: it.name }, it.name));
  if (level === "success") {
    row.append(el("span", { class: "detail" }, `${it.id}`, el("span", { class: "arrow" }, "→"), el("span", { class: "new" }, `${it.newId}`)));
    row.classList.add("copyable");
    row.title = "Click to copy the new id";
    row.addEventListener("click", () => {
      navigator.clipboard.writeText(`${it.newId}`).catch(() => {});
      row.classList.add("copied");
      setTimeout(() => row.classList.remove("copied"), 1200);
    });
  } else {
    row.append(el("span", { class: "detail" }, `${it.id}  ${it.reason || ev.log}`));
  }
  row.dataset.text = ev.log;
  return row;
}

function addLog(ev) {
  const log = $("log");
  const stick = log.scrollTop + log.clientHeight >= log.scrollHeight - 8;
  log.append(logRow(ev));
  state.logLines++;
  while (state.logLines > 3000) {
    log.firstChild.remove();
    state.logLines--;
  }
  if (stick) log.scrollTop = log.scrollHeight;
}

function applyState(s) {
  const newRun = s.run && s.run.id !== state.runId;
  if (newRun || !s.run) {
    state.items.clear();
    if (newRun) {
      $("log").replaceChildren();
      state.logLines = 0;
    }
  }
  state.runId = s.run ? s.run.id : null;
  for (const i of s.items || []) state.items.set(i.id, i);
  const first = !state.app;
  state.app = s;
  renderWho();
  renderSettings();
  renderSetup();
  schedule();
  if (first && !ready() && !location.hash) location.hash = "#setup";
}

function connect() {
  const es = new EventSource(`/api/events?t=${encodeURIComponent(token)}`);
  es.addEventListener("state", (e) => applyState(JSON.parse(e.data)));
  es.addEventListener("item", (e) => {
    const ev = JSON.parse(e.data);
    if (ev.item) state.items.set(ev.item.id, ev.item);
    schedule();
  });
  es.addEventListener("run", (e) => {
    const ev = JSON.parse(e.data);
    if (!ev.run || !state.app) return;
    if (ev.run.id !== state.runId) return refresh();
    state.app.run = ev.run;
    watchRunEnd(ev.run);
    schedule();
  });
  es.addEventListener("bye", () => {
    es.close();
    state.leaving = true;
    document.body.classList.add("restarting");
    waitForSilk(0);
  });
  es.addEventListener("log", (e) => {
    addLog(JSON.parse(e.data));
  });
  es.onerror = () => {
    if (state.leaving) return;
    es.close();
    setTimeout(connect, 1500);
  };
}

function waitForSilk(tries) {
  if (tries > 60) {
    document.body.dataset.restart = "Silk closed. You can close this window.";
    return;
  }
  setTimeout(async () => {
    try {
      const res = await fetch("/api/state", { headers: { "X-Silk-Token": token } });
      if (res.ok) return location.reload();
    } catch {}
    waitForSilk(tries + 1);
  }, 1000);
}

async function refresh() {
  try {
    applyState(await api("/api/state"));
  } catch (err) {
    console.error(err);
  }
}

async function loadHistory() {
  state.runs = await api("/api/runs").catch(() => []);
  renderHistory();
}

function renderHistory() {
  const runs = state.runs || [];
  const query = $("history-search").value.replace(/\D/g, "");
  const shown = query
    ? runs.filter((r) => (r.pairs || []).some((p) => `${p.oldId}`.includes(query) || `${p.newId}`.includes(query)))
    : runs;
  $("runs-empty").hidden = shown.length > 0;
  $("runs-empty").textContent = query ? "No run has that id." : "No runs yet. They show up here after your first reupload.";
  $("clear-history").hidden = runs.length === 0;
  $("runs").replaceChildren(
    ...shown.map((r) => {
      const started = new Date(r.started);
      const failed = r.failed || [];
      const li = el(
        "li",
        {},
        el(
          "div",
          { class: "run-row" },
          el(
            "div",
            {},
            el("div", { class: "what" }, `${r.pairs ? r.pairs.length : 0} ${typeWords[r.assetType] || "assets"} reuploaded`),
            el("div", { class: "when" }, started.toLocaleString(undefined, { dateStyle: "medium", timeStyle: "short" })),
          ),
          el("div", { class: "nums" }, failed.length ? el("b", {}, `${failed.length} failed`) : ""),
          el("a", { class: "export", href: `/api/runs/${r.id}/export?t=${encodeURIComponent(token)}`, download: "" }, "Export JSON"),
        ),
      );
      if (query) {
        const hits = (r.pairs || []).filter((p) => `${p.oldId}`.includes(query) || `${p.newId}`.includes(query)).slice(0, 20);
        li.append(el("ul", { class: "run-match" }, ...hits.map((p) => el("li", {}, `${p.oldId}`, " → ", el("b", {}, `${p.newId}`)))));
      } else if (failed.length) {
        li.append(el("ul", { class: "run-fails" }, ...failed.slice(0, 50).map((f) => el("li", {}, `${f.name} (${f.id}): ${f.reason}`))));
      }
      return li;
    }),
  );
}

$("history-search").addEventListener("input", renderHistory);

let clearArmed = 0;
$("clear-history").addEventListener("click", async () => {
  const button = $("clear-history");
  if (!clearArmed) {
    button.textContent = "Click again to clear";
    clearArmed = setTimeout(() => {
      clearArmed = 0;
      button.textContent = "Clear history";
    }, 3000);
    return;
  }
  clearTimeout(clearArmed);
  clearArmed = 0;
  button.textContent = "Clear history";
  await api("/api/runs", { method: "DELETE" }).catch((err) => alertLine(err));
  loadHistory();
});

function alertLine(err) {
  $("runs-empty").hidden = false;
  $("runs-empty").textContent = `Couldn't clear history: ${err.message}`;
}

function notifyDone(run) {
  if (!document.hidden || !("Notification" in window) || Notification.permission !== "granted") return;
  const word = typeWords[run.assetType] || "assets";
  const body = run.failed ? `${run.done} done, ${run.failed} failed.` : `${run.done} done.`;
  new Notification(run.state === "Cancelled" ? `Cancelled reuploading ${word}` : `Finished reuploading ${word}`, { body, icon: "logo.svg" });
}

function watchRunEnd(run) {
  if (!run) return;
  const finished = run.state === "Finished" || run.state === "Cancelled";
  if (!finished && "Notification" in window && Notification.permission === "default") Notification.requestPermission();
  if (finished && state.lastRunState && state.lastRunState !== run.state && state.lastRunId === run.id) notifyDone(run);
  state.lastRunState = run.state;
  state.lastRunId = run.id;
}

function renderSetup() {
  const a = state.app;
  if (!a) return;
  const s = setupSteps();
  $("step-cookie").classList.toggle("done", s.cookie);
  $("step-key").classList.toggle("done", s.key);
  $("step-plugin").classList.toggle("done", !!a.pluginSeen);
  $("state-cookie").textContent = s.cookie
    ? `Connected as ${a.user.displayName || a.user.name} (@${a.user.name}). Click to switch accounts.`
    : "Silk downloads assets with your login cookie.";
  $("state-key").textContent = s.key ? `Key saved (${a.userKey}). Click to replace it.` : "Uploads go through Roblox Open Cloud, which needs a key.";
  $("state-plugin").textContent = a.pluginSeen
    ? "Plugin connected."
    : a.pluginInstalled
      ? "Installed. Restart Studio and open the Silk panel from the Plugins tab."
      : "The plugin finds ids in your place and swaps the new ones in.";
  $("btn-install").textContent = a.pluginInstalled ? "Reinstall plugin" : "Install plugin";
  const all = s.cookie && s.key && a.pluginSeen;
  $("setup-done").hidden = !all;
  $("setup-badge").hidden = ready();
}

function renderSettings() {
  const a = state.app;
  if (!a) return;
  $("fact-account").textContent = a.user && a.user.id ? `${a.user.displayName || a.user.name} (@${a.user.name})` : "Not connected";
  $("fact-key").textContent = a.userKey || "Not added";
  if (document.activeElement !== $("port")) $("port").value = a.port;
  $("data-dir").textContent = `Settings and history live in ${a.dataDir}. Your cookie and keys are encrypted there.`;

  const u = a.update;
  $("update-pill").hidden = !u;
  $("update-actions").hidden = !u;
  if (u) $("update-link").dataset.url = u.url;
  $("update-text").textContent = u
    ? `Silk ${u.tag.replace(/^v/, "")} is out. You're on ${a.version}.`
    : a.latest ? `You're on Silk ${a.version}, the latest version.` : `You're on Silk ${a.version}. Silk checks GitHub for new versions while it's open.`;

  const q = a.quota;
  $("quota").hidden = !q;
  if (q) {
    $("quota-text").textContent = `${q.used} of ${q.limit}`;
    $("quota-fill").style.width = `${Math.min(100, (q.used / q.limit) * 100)}%`;
  }
}

$("update-link").addEventListener("click", (e) => {
  e.preventDefault();
  post("/api/open-release", { url: e.currentTarget.dataset.url }).catch(() => {});
});

$("update-now").addEventListener("click", async () => {
  const button = $("update-now");
  button.disabled = true;
  button.textContent = "Updating…";
  $("msg-update").textContent = "Downloading the new version. Silk restarts by itself when it's done.";
  try {
    await post("/api/update");
  } catch (err) {
    button.disabled = false;
    button.textContent = "Update now";
    $("msg-update").textContent = err.message;
  }
});

$("open-data").addEventListener("click", () => post("/api/data/open").catch(() => {}));

let forgetArmed = 0;
$("forget-ids").addEventListener("click", async () => {
  const button = $("forget-ids");
  if (!forgetArmed) {
    button.textContent = "Click again to forget";
    forgetArmed = setTimeout(() => {
      forgetArmed = 0;
      button.textContent = "Forget reuploaded ids";
    }, 3000);
    return;
  }
  clearTimeout(forgetArmed);
  forgetArmed = 0;
  button.textContent = "Forget reuploaded ids";
  try {
    await post("/api/forget");
    $("msg-data").textContent = "Done. The next run uploads everything again.";
  } catch (err) {
    $("msg-data").textContent = `Couldn't forget the ids: ${err.message}`;
  }
});

function bindForm(formId, msgId, run) {
  $(formId).addEventListener("submit", async (e) => {
    e.preventDefault();
    const button = e.submitter || $(formId).querySelector("button");
    const msg = $(msgId);
    button.disabled = true;
    msg.className = "msg";
    msg.textContent = "Checking with Roblox…";
    try {
      msg.textContent = (await run()) || "Saved";
      msg.classList.add("ok");
      refresh();
    } catch (err) {
      msg.textContent = err.message;
      msg.classList.add("bad");
    } finally {
      button.disabled = false;
    }
  });
}

bindForm("form-cookie", "msg-cookie", async () => {
  const user = await post("/api/cookie", { cookie: $("cookie").value });
  $("cookie").value = "";
  $("step-cookie").classList.remove("open");
  return `Connected as ${user.displayName || user.name}`;
});

bindForm("form-key", "msg-key", async () => {
  await post("/api/key", { key: $("key").value.trim() });
  $("key").value = "";
  $("step-key").classList.remove("open");
  return "Key saved";
});

bindForm("form-port", "msg-port", async () => {
  await post("/api/port", { port: Number($("port").value) });
  return "Saved. Restart Silk to use the new port.";
});

for (const id of ["step-cookie", "step-key"]) {
  $(id).querySelector(".step-head").addEventListener("click", () => {
    if ($(id).classList.contains("done")) $(id).classList.toggle("open");
  });
}

$("btn-install").addEventListener("click", async () => {
  const msg = $("msg-plugin");
  msg.className = "msg";
  try {
    await post("/api/plugin/install");
    msg.textContent = "Installed. Restart Roblox Studio to load it.";
    msg.classList.add("ok");
    refresh();
  } catch (err) {
    msg.textContent = err.message;
    msg.classList.add("bad");
  }
});
$("btn-folder").addEventListener("click", () => post("/api/plugin/open").catch(() => {}));

for (const chip of document.querySelectorAll(".chip")) {
  chip.addEventListener("click", () => {
    for (const c of document.querySelectorAll(".chip")) c.setAttribute("aria-pressed", String(c === chip));
    $("log").dataset.filter = chip.dataset.filter;
  });
}

$("btn-copy").addEventListener("click", async () => {
  const filter = $("log").dataset.filter;
  const rows = [...$("log").children].filter((r) => filter === "all" || r.classList.contains(filter));
  await navigator.clipboard.writeText(rows.map((r) => r.dataset.text || r.textContent).join("\n"));
  $("btn-copy").textContent = "Copied";
  setTimeout(() => ($("btn-copy").textContent = "Copy"), 1200);
});

$("btn-pause").addEventListener("click", () => {
  const paused = state.app && state.app.run && state.app.run.state === "Paused";
  post(paused ? "/api/run/resume" : "/api/run/pause");
});
$("btn-cancel").addEventListener("click", () => post("/api/run/cancel"));
$("port").addEventListener("input", (e) => (e.target.value = e.target.value.replace(/\D/g, "")));

window.addEventListener("hashchange", () => {
  setView();
  if (location.hash === "#settings") post("/api/update/check").catch(() => {});
});
window.addEventListener("focus", () => post("/api/update/check").catch(() => {}));
setInterval(schedule, 1000);
setInterval(refresh, 5000);

setView();
refresh();
connect();
