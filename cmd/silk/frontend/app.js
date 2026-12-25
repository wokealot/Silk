"use strict";

const params = new URLSearchParams(location.search);
if (params.get("t")) {
  sessionStorage.setItem("silk-token", params.get("t"));
  history.replaceState(null, "", location.pathname + location.hash);
}
const token = sessionStorage.getItem("silk-token") || "";

const $ = (id) => document.getElementById(id);

const state = { app: null, items: new Map(), logLines: 0, runId: null, frame: 0, finishes: [], idleShown: false, logQuery: "" };
const calm = window.matchMedia("(prefers-reduced-motion: reduce)");
const terminal = new Set(["Done", "Failed", "Skipped"]);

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

function ago(t) {
  const s = Math.max(0, (Date.now() - new Date(t).getTime()) / 1000);
  if (s < 60) return "just now";
  if (s < 3600) return `${Math.floor(s / 60)}m ago`;
  if (s < 86400) return `${Math.floor(s / 3600)}h ago`;
  return `${Math.floor(s / 86400)}d ago`;
}

function realTime(t) {
  return t && !t.startsWith("0001");
}

function countTo(node, target) {
  const from = Number(node.dataset.value || 0);
  node.dataset.value = target;
  if (calm.matches || from === target) {
    node.textContent = target.toLocaleString();
    return;
  }
  const start = performance.now() + 250;
  const step = (now) => {
    const t = Math.max(0, Math.min(1, (now - start) / 900));
    const eased = t === 1 ? 1 : 1 - Math.exp(-7 * t) * Math.cos(6 * t);
    node.textContent = Math.round(from + (target - from) * eased).toLocaleString();
    if (t < 1) requestAnimationFrame(step);
  };
  requestAnimationFrame(step);
}

function replay(node) {
  node.classList.remove("enter");
  void node.offsetWidth;
  node.classList.add("enter");
  state.idleKey = null;
}

function timeLeft(run, handled) {
  const now = Date.now();
  const recent = state.finishes.filter((t) => now - t < 120000);
  if (handled < 5 || recent.length < 2) return "";
  const window = Math.max((now - recent[0]) / 1000, 1);
  const pace = recent.length / window;
  const secs = (run.total - handled) / pace;
  if (!isFinite(secs) || secs <= 0) return "";
  if (secs < 60) return "Less than a minute left";
  const mins = Math.round(secs / 60);
  if (mins < 60) return `About ${mins} min left`;
  const hours = Math.floor(mins / 60);
  return `About ${hours}h ${mins % 60}m left`;
}

function pluginStatus(a) {
  if (!ready()) return ["warn", "Finish setup first"];
  if (a.pluginSeen) return ["ok", "Plugin connected"];
  if (a.pluginInstalled) return ["", "Open the Silk panel in Studio"];
  return ["warn", "Plugin not installed"];
}

const kinds = ["Animation", "Sound", "Mesh", "Image"];
const kindVar = { Animation: "--type-animation", Sound: "--type-sound", Mesh: "--type-mesh", Image: "--type-image" };
const kindIcon = {
  Animation: '<path d="M8 5.5v13l10.5-6.5z"/>',
  Sound: '<path d="M4 9.5v5h3.5L12 18V6L7.5 9.5z"/><path d="M15.5 9a4 4 0 0 1 0 6M18 6.5a7.5 7.5 0 0 1 0 11"/>',
  Mesh: '<path d="M12 3 4 7.5v9L12 21l8-4.5v-9z"/><path d="M4 7.5 12 12l8-4.5M12 12v9"/>',
  Image: '<rect x="3.5" y="5" width="17" height="14" rx="2.5"/><circle cx="9" cy="10" r="1.6"/><path d="m20.5 16-5-5-8 8"/>',
};
const svgNS = "http://www.w3.org/2000/svg";

function svg(tag, attrs = {}) {
  const node = document.createElementNS(svgNS, tag);
  for (const [k, v] of Object.entries(attrs)) node.setAttribute(k, v);
  return node;
}

function chip(kind) {
  const node = el("span", { class: "kind", style: `--series: var(${kindVar[kind]})` });
  node.innerHTML = `<svg viewBox="0 0 24 24" aria-hidden="true">${kindIcon[kind]}</svg>`;
  return node;
}

function plural(kind, n) {
  const word = typeWords[kind] || "assets";
  return n === 1 ? word.replace(/s$/, "") : word;
}

function title(word) {
  return word[0].toUpperCase() + word.slice(1);
}

function spark(values) {
  const w = 200, h = 38, max = Math.max(1, ...values);
  const pts = values.map((v, i) => [(i / (values.length - 1)) * w, h - (v / max) * (h - 3) - 1.5]);
  const line = pts.map((p, i) => `${i ? "L" : "M"}${p[0].toFixed(1)} ${p[1].toFixed(1)}`).join(" ");
  const node = svg("svg", { class: "spark", viewBox: `0 0 ${w} ${h}`, preserveAspectRatio: "none", "aria-hidden": "true" });
  node.append(svg("path", { class: "area", d: `${line} L${w} ${h} L0 ${h} Z` }), svg("path", { class: "line", d: line, pathLength: 1, "vector-effect": "non-scaling-stroke" }));
  return node;
}

function renderTiles(a) {
  const month = a.month || {};
  const daily = a.daily || [];
  $("tiles").replaceChildren(
    ...kinds.map((kind, i) => {
      const num = el("span", { class: "num", "data-value": 0 }, "0");
      requestAnimationFrame(() => countTo(num, month[kind] || 0));
      const values = daily.map((d) => d.counts[kind] || 0);
      return el(
        "article",
        { class: "card tile", style: `--series: var(${kindVar[kind]}); --i:${i + 2}` },
        chip(kind),
        el("span", { class: "label" }, title(typeWords[kind])),
        num,
        values.some(Boolean) ? spark(values) : el("span", { class: "spark-none" }, "Nothing in the last 30 days"),
      );
    }),
  );
}

function niceMax(n) {
  if (n <= 4) return 4;
  const step = Math.pow(10, Math.floor(Math.log10(n)));
  for (const m of [1, 2, 2.5, 5, 10]) if (m * step >= n) return m * step;
  return 10 * step;
}

function renderChart(a) {
  const days = a.daily || [];
  const box = $("chart");
  const tip = $("chart-tip");
  const w = Math.max(box.clientWidth, 300), h = box.clientHeight || 230;
  const left = 34, bottom = 22, top = 6;
  const plotW = w - left, plotH = h - bottom - top;
  const totals = days.map((d) => kinds.reduce((t, k) => t + (d.counts[k] || 0), 0));
  const max = niceMax(Math.max(0, ...totals));
  const root = svg("svg", { viewBox: `0 0 ${w} ${h}`, role: "img", "aria-label": "Uploads per day for the last 30 days" });

  const grid = svg("g", { class: "grid" });
  const axis = svg("g", { class: "axis" });
  for (let i = 0; i <= 2; i++) {
    const v = (max / 2) * i;
    const y = top + plotH - (v / max) * plotH;
    if (i === 0 || totals.some(Boolean)) grid.append(svg("line", { x1: left, x2: w, y1: y, y2: y }));
    const label = svg("text", { x: left - 8, y: y + 4, "text-anchor": "end" });
    label.textContent = totals.some(Boolean) ? v.toLocaleString() : "";
    axis.append(label);
  }
  root.append(grid, axis);

  const slot = plotW / Math.max(days.length, 1);
  const barW = Math.max(3, Math.min(18, slot - 2));
  const fmt = (d) => new Date(`${d}T00:00:00`).toLocaleDateString(undefined, { month: "short", day: "numeric" });

  days.forEach((d, i) => {
    const x = left + i * slot + (slot - barW) / 2;
    const col = svg("g", { class: "col" });
    col.append(svg("rect", { class: "hover", x: left + i * slot, y: top, width: slot, height: plotH, rx: 4 }));
    const clipId = `bar-${i}`;
    const fullH = (totals[i] / max) * plotH;
    if (fullH > 0) {
      const clip = svg("clipPath", { id: clipId });
      clip.append(svg("rect", { x, y: top + plotH - fullH, width: barW, height: fullH + 4, rx: 4 }));
      col.append(clip);
      const bars = svg("g", { class: "bar", style: `--b:${i}` });
      const clipped = svg("g", { "clip-path": `url(#${clipId})` });
      let y = top + plotH;
      for (const k of kinds) {
        const n = d.counts[k] || 0;
        if (!n) continue;
        const segH = (n / max) * plotH;
        y -= segH;
        clipped.append(svg("rect", { class: "seg", x, y: y + 1, width: barW, height: Math.max(segH - 2, 1), fill: `var(${kindVar[k]})` }));
      }
      bars.append(clipped);
      col.append(bars);
    }
    const hit = svg("rect", { class: "hit", x: left + i * slot, y: top, width: slot, height: plotH + bottom });
    col.append(hit);
    hit.addEventListener("mouseenter", () => {
      col.classList.add("on");
      tip.replaceChildren(
        el("b", {}, `${fmt(d.date)} · ${totals[i].toLocaleString()} total`),
        ...kinds.map((k) => el("div", {}, el("span", { class: "sw", style: `--series: var(${kindVar[k]})` }), el("span", {}, title(typeWords[k])), el("span", {}, (d.counts[k] || 0).toLocaleString()))),
      );
      tip.hidden = false;
      const cx = left + i * slot + slot / 2;
      const tw = tip.offsetWidth;
      const right = cx + slot / 2 + 10;
      const x = right + tw <= w ? right : cx - slot / 2 - 10 - tw;
      tip.style.left = `${box.offsetLeft + Math.max(0, x)}px`;
      tip.style.top = `${box.offsetTop + top}px`;
    });
    hit.addEventListener("mouseleave", () => {
      col.classList.remove("on");
      tip.hidden = true;
    });
    root.append(col);
  });

  for (const i of [0, Math.floor(days.length / 2), days.length - 1]) {
    if (!days[i]) continue;
    const label = svg("text", { x: left + i * slot + slot / 2, y: h - 4, "text-anchor": i === 0 ? "start" : i === days.length - 1 ? "end" : "middle" });
    label.textContent = i === days.length - 1 ? "Today" : fmt(days[i].date);
    axis.append(label);
  }

  if (!totals.some(Boolean)) {
    const note = svg("text", { class: "empty-note", x: left + plotW / 2, y: top + plotH / 2 });
    note.textContent = "Nothing uploaded in the last 30 days yet";
    root.append(note);
  }

  const table = el("table", { class: "sr-only" }, el("tr", {}, el("th", {}, "Day"), ...kinds.map((k) => el("th", {}, title(typeWords[k])))));
  for (const d of days) table.append(el("tr", {}, el("td", {}, d.date), ...kinds.map((k) => el("td", {}, String(d.counts[k] || 0)))));
  box.replaceChildren(root, table);

  $("legend").replaceChildren(...kinds.map((k) => el("li", {}, el("span", { class: "sw", style: `--series: var(${kindVar[k]})` }), title(typeWords[k]))));
}

function renderQuota(a) {
  const q = a.quota;
  const card = $("quota-card");
  card.classList.remove("near", "out", "unknown");
  $("q-warn").hidden = true;
  if (q && q.limit) {
    const used = q.used / q.limit;
    if (used >= 0.95) card.classList.add("out");
    else if (used >= 0.8) card.classList.add("near");
    if (used >= 0.8) {
      $("q-warn").hidden = false;
      $("q-warn").textContent = used >= 1 ? "⛔ Out of sound uploads" : used >= 0.95 ? "⛔ Almost out of sound uploads" : "⚠ Getting close to the cap";
    }
    countTo($("q-used"), q.used);
    $("q-limit").textContent = q.limit.toLocaleString();
    requestAnimationFrame(() => ($("q-ring").style.strokeDasharray = `${Math.min(100, used * 100)} 100`));
    const left = Math.max(q.limit - q.used, 0).toLocaleString();
    const reset = realTime(q.resetAt) ? ` · Resets ${new Date(q.resetAt).toLocaleDateString(undefined, { month: "short", day: "numeric" })}` : "";
    $("q-foot").textContent = `${left} left${reset}`;
    return;
  }
  card.classList.add("unknown");
  $("q-used").textContent = "–";
  $("q-used").dataset.value = 0;
  $("q-limit").textContent = "–";
  $("q-ring").style.strokeDasharray = "0 100";
  $("q-foot").textContent = a.userKey ? "Couldn't read your sound quota from Roblox." : "Add your API key in setup to see this.";
}

function renderRecent(a) {
  const runs = a.recent || [];
  $("recent-none").hidden = runs.length > 0;
  $("recent-list").replaceChildren(
    ...runs.map((r, i) =>
      el(
        "li",
        { style: `--series: var(${kindVar[r.assetType] || "--muted"}); --r:${i}` },
        chip(r.assetType),
        el("span", {}, el("b", {}, r.done || !r.failed ? `${r.done.toLocaleString()} ${plural(r.assetType, r.done)}` : `${r.failed.toLocaleString()} ${plural(r.assetType, r.failed)} failed`)),
        r.failed && r.done ? el("span", { class: "bad-pill" }, `${r.failed} failed`) : el("span"),
        el("span", { class: "when" }, ago(r.ended)),
      ),
    ),
  );
}

function renderTotals(a) {
  const t = a.totals || { reuploaded: 0, failed: 0, runs: 0, remembered: 0 };
  countTo($("total-done"), t.reuploaded);
  $("t-runs").textContent = t.runs.toLocaleString();
  $("t-ids").textContent = t.remembered.toLocaleString();
  const tried = t.reuploaded + t.failed;
  $("t-rate").textContent = tried ? `${Math.round((t.reuploaded / tried) * 1000) / 10}%` : "–";

  const month = a.month || {};
  const sum = kinds.reduce((n, k) => n + (month[k] || 0), 0);
  $("share").replaceChildren(
    ...kinds
      .filter((k) => month[k])
      .map((k) => {
        const seg = el("span", { style: `--series: var(${kindVar[k]}); width: 0`, title: `${title(typeWords[k])}: ${month[k]}` });
        requestAnimationFrame(() => (seg.style.width = `${(month[k] / sum) * 100}%`));
        return seg;
      }),
  );
  $("share-legend").replaceChildren(
    ...kinds.map((k) => el("li", {}, el("span", { class: "sw", style: `--series: var(${kindVar[k]})` }), title(typeWords[k]), el("b", {}, sum ? `${Math.round(((month[k] || 0) / sum) * 100)}%` : "0%"))),
  );
  $("share-wrap").hidden = !sum;
}

function renderIdle() {
  const a = state.app;
  if (!a) return;

  const [tone, text] = pluginStatus(a);
  $("idle-status").className = `status ${tone}`;
  $("idle-status-text").textContent = text;
  const name = a.user && (a.user.displayName || a.user.name);
  $("idle-title").textContent = name ? `Hey ${name} 👋` : "Ready to reupload";
  $("idle-sub").replaceChildren(
    ready() ? "Open Silk in Studio and press Reupload all." : el("span", {}, "Silk isn't set up yet. ", el("a", { href: "#setup" }, "Finish setup"), " to get going."),
  );

  const r = a.resume;
  $("resume").hidden = !r;
  if (r && r.waiting) {
    const q = a.quota;
    const left = q && q.limit ? q.limit - q.used : null;
    const reset = q && realTime(q.resetAt) ? new Date(q.resetAt).toLocaleDateString(undefined, { month: "short", day: "numeric" }) : "";
    const blocked = left !== null && left <= 0;
    $("resume").classList.add("waiting");
    $("resume-title").textContent = `${r.remaining} ${plural("Sound", r.remaining)} waiting for your quota`;
    $("resume-text").textContent = blocked
      ? `They didn't fit in this month's sound uploads. Come back after your quota resets${reset ? ` on ${reset}` : ""} and upload them from here.`
      : `Your quota has room again. Upload them now, then Reupload all in Studio swaps them in instantly.`;
    $("btn-resume").textContent = blocked ? (reset ? `Resets ${reset}` : "Waiting for reset") : `Upload the remaining ${r.remaining}`;
    $("btn-resume").disabled = blocked;
  } else if (r) {
    const started = new Date(r.started).toLocaleString(undefined, { dateStyle: "medium", timeStyle: "short" });
    $("resume").classList.remove("waiting");
    $("resume-title").textContent = "Your last run stopped early";
    $("resume-text").textContent = `${r.remaining} ${plural(r.assetType, r.remaining)} were left from a run started ${started}. Resume uploads the rest, then Reupload all in Studio swaps them in instantly.`;
    $("btn-resume").textContent = "Resume";
    $("btn-resume").disabled = false;
  }

  const key = JSON.stringify([a.month, a.daily, a.quota, a.recent, a.totals]);
  if (key === state.idleKey) return;
  state.idleKey = key;
  renderTiles(a);
  renderChart(a);
  renderQuota(a);
  renderRecent(a);
  renderTotals(a);
}

window.addEventListener("resize", () => {
  if (state.app && !$("run-empty").hidden) renderChart(state.app);
});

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
  if (view === "run" && !$("run-empty").hidden) {
    replay($("run-empty"));
    renderIdle();
  }
}

function renderWho() {
  const a = state.app;
  const who = $("who");
  who.replaceChildren();
  if (!a) return;
  const text = el("div", { class: "who-text" });
  if (a.user && a.user.id) {
    who.append(a.avatar ? el("img", { src: a.avatar, alt: "" }) : el("img", { alt: "" }));
    text.append(el("b", {}, a.user.displayName || a.user.name), el("span", { class: "handle" }, `@${a.user.name}`));
    who.title = `${a.user.displayName || a.user.name} (@${a.user.name})`;
  } else {
    text.append(a.signingIn ? "Signing in…" : "Not signed in");
  }
  who.append(text);
}

function closeWhoMenu() {
  $("who-menu").hidden = true;
  $("who").setAttribute("aria-expanded", "false");
}

function addAccount() {
  closeWhoMenu();
  location.hash = "#setup";
  $("step-cookie").classList.add("open");
  $("cookie").focus();
}

async function switchAccount(id, row) {
  const menu = $("who-menu");
  menu.querySelector(".menu-msg")?.remove();
  row.disabled = true;
  try {
    await post("/api/account/switch", { id });
    closeWhoMenu();
    refresh();
  } catch (err) {
    row.disabled = false;
    menu.append(el("p", { class: "menu-msg" }, err.message));
  }
}

function renderWhoMenu() {
  const accounts = (state.app && state.app.accounts) || [];
  const rows = accounts.map((acc) =>
    el(
      "button",
      { class: "menu-item", type: "button", role: "menuitem", ...(acc.active ? { "aria-current": "true" } : {}), onclick: (e) => (acc.active ? closeWhoMenu() : switchAccount(acc.id, e.currentTarget)) },
      acc.avatar ? el("img", { class: "initial", src: acc.avatar, alt: "" }) : el("span", { class: "initial" }, acc.name.slice(0, 1).toUpperCase()),
      el("span", { class: "name" }, `@${acc.name}`),
      el("span", { class: "menu-side" }, acc.active ? "In use" : acc.keySet ? "" : "No key"),
    ),
  );
  rows.push(el("button", { class: "menu-item add", type: "button", role: "menuitem", onclick: addAccount }, el("span", { class: "initial" }, "+"), el("span", { class: "name" }, "Add account")));
  $("who-menu").replaceChildren(...rows);
}

$("who").addEventListener("click", (e) => {
  e.stopPropagation();
  const menu = $("who-menu");
  if (!menu.hidden) return closeWhoMenu();
  renderWhoMenu();
  menu.hidden = false;
  $("who").setAttribute("aria-expanded", "true");
});
document.addEventListener("click", (e) => {
  if (!$("who-menu").hidden && !$("who-menu").contains(e.target)) closeWhoMenu();
});
document.addEventListener("keydown", (e) => {
  if (e.key === "Escape") closeWhoMenu();
});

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
  return (s.cookie || !!(state.app && state.app.signingIn)) && s.key;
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
  const idle = $("run-empty");
  const live = $("run-live");
  const wasIdle = !idle.hidden;
  idle.hidden = !!run;
  live.hidden = !run;
  if (!run) {
    if (!wasIdle || !state.idleShown) {
      state.idleShown = true;
      replay(idle);
    }
    renderIdle();
    return;
  }
  if (wasIdle) replay(live);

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

  const eta = finished || run.state === "Paused" ? "" : timeLeft(run, handled);
  $("eta").hidden = !eta;
  $("eta").textContent = eta;

  $("btn-pause").hidden = finished;
  $("btn-cancel").hidden = finished;
  const retryable = finished ? [...state.items.values()].filter((i) => i.state === "Failed" && i.retry).length : 0;
  $("btn-retry").hidden = !retryable;
  if (retryable && !$("btn-retry").disabled) $("btn-retry").textContent = `Retry ${retryable} failed`;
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
    ...failed.map((i) => el("li", {}, el("span", {}, `${i.name} (${i.id})`), el("span", {}, i.reason || "", i.retry === false ? el("span", { class: "tag" }, "Retry won't help") : ""))),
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
  const row = logRow(ev);
  if (state.logQuery && !row.textContent.toLowerCase().includes(state.logQuery)) row.classList.add("no-match");
  log.append(row);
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
      state.finishes = [];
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
    if (ev.item) {
      const before = state.items.get(ev.item.id);
      if (terminal.has(ev.item.state) && !(before && terminal.has(before.state))) {
        state.finishes.push(Date.now());
        if (state.finishes.length > 500) state.finishes.shift();
      }
      state.items.set(ev.item.id, ev.item);
    }
    schedule();
  });
  es.addEventListener("run", (e) => {
    const ev = JSON.parse(e.data);
    if (!ev.run || !state.app) return;
    if (ev.run.id !== state.runId) return refresh();
    state.app.run = ev.run;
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

function toggleIds(button, li, r) {
  const open = li.querySelector(".run-ids");
  if (open) {
    open.remove();
    button.textContent = "Show ids";
    return;
  }
  button.textContent = "Hide ids";
  const text = r.pairs.map((p) => `${p.oldId} → ${p.newId}`).join("\n");
  const copy = el("button", { class: "ghost small", type: "button" }, "Copy all");
  copy.addEventListener("click", () => {
    navigator.clipboard.writeText(text).catch(() => {});
    copy.textContent = "Copied";
    setTimeout(() => (copy.textContent = "Copy all"), 1200);
  });
  li.append(el("div", { class: "run-ids" }, copy, el("pre", {}, text)));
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
          (r.pairs || []).length ? el("button", { class: "ghost small", type: "button", onclick: (e) => toggleIds(e.currentTarget, li, r) }, "Show ids") : "",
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

function renderSetup() {
  const a = state.app;
  if (!a) return;
  const s = setupSteps();
  $("step-cookie").classList.toggle("done", s.cookie);
  $("step-key").classList.toggle("done", s.key);
  $("step-plugin").classList.toggle("done", !!a.pluginSeen);
  $("state-cookie").textContent = s.cookie
    ? `Connected as ${a.user.displayName || a.user.name} (@${a.user.name}). Click to add or change accounts.`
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

async function accountAction(path, id, button) {
  const msg = $("msg-accounts");
  button.disabled = true;
  msg.className = "msg";
  msg.textContent = "";
  try {
    await post(path, { id });
    refresh();
  } catch (err) {
    msg.textContent = err.message;
    msg.classList.add("bad");
    button.disabled = false;
  }
}

function renderAccounts(accounts) {
  const list = $("accounts");
  list.hidden = accounts.length < 2;
  list.replaceChildren(...accounts.map((acc) => {
    const side = acc.active
      ? [el("span", { class: "muted" }, "In use")]
      : [
          el("button", { class: "small", onclick: (e) => accountAction("/api/account/switch", acc.id, e.currentTarget) }, "Switch"),
          el("button", { class: "small ghost", onclick: (e) => accountAction("/api/account/remove", acc.id, e.currentTarget) }, "Remove"),
        ];
    return el("li", {}, el("span", { class: "name" }, `@${acc.name}`, acc.keySet ? "" : " (no API key yet)"), ...side);
  }));
}

const ACCENTS = [
  ["red", "Red"],
  ["mono", "Mono"],
  ["blue", "Blue"],
  ["purple", "Purple"],
  ["pink", "Pink"],
];

function renderAccent(current) {
  document.documentElement.dataset.accent = current;
  const box = $("swatches");
  if (box.childElementCount === 0) {
    for (const [id, label] of ACCENTS) {
      box.append(
        el(
          "button",
          { class: "swatch", type: "button", role: "radio", "data-accent": id, onclick: () => pickAccent(id) },
          el("span", { class: "dot" }),
          label,
        ),
      );
    }
  }
  for (const b of box.children) b.setAttribute("aria-checked", String(b.dataset.accent === current));
}

async function pickAccent(id) {
  renderAccent(id);
  try {
    await post("/api/accent", { accent: id });
  } catch {
    refresh();
  }
}

function renderSettings() {
  const a = state.app;
  if (!a) return;
  renderAccent(a.accent || "red");
  $("fact-account").textContent = a.user && a.user.id ? `${a.user.displayName || a.user.name} (@${a.user.name})` : "Not connected";
  $("fact-key").textContent = a.userKey || "Not added";
  renderAccounts(a.accounts || []);
  if (document.activeElement !== $("port")) $("port").value = a.port;
  $("data-dir").textContent = `Settings and history live in ${a.dataDir}. Your cookie and keys are encrypted there.`;

  const u = a.update;
  $("brand-ver").textContent = a.version ? `v${a.version}` : "";
  renderUpdate(u);
  $("update-actions").hidden = !u;
  if (u) $("update-link").dataset.url = u.url;
  $("update-text").textContent = u
    ? `Silk ${u.tag.replace(/^v/, "")} is out. You're on ${a.version}.`
    : a.latest ? `You're on Silk ${a.version}, the latest version.` : `You're on Silk ${a.version}. Silk checks GitHub for new versions while it's open.`;

  const q = a.quota;
  $("quota").hidden = !q;
  if (q) {
    $("quota-text").textContent = `${q.used.toLocaleString()} of ${q.limit.toLocaleString()}`;
    const share = q.used / q.limit;
    $("quota-fill").style.width = `${Math.min(100, share * 100)}%`;
    $("quota-fill").style.background = share >= 0.95 ? "var(--bad)" : share >= 0.8 ? "var(--wait)" : "";
  }
}

$("update-link").addEventListener("click", (e) => {
  e.preventDefault();
  post("/api/open-release", { url: e.currentTarget.dataset.url }).catch(() => {});
});

function dismissedTag() {
  try {
    return localStorage.getItem("silk-dismissed-update") || "";
  } catch {
    return "";
  }
}

function renderUpdate(u) {
  const pill = $("update-pill");
  pill.hidden = !u;
  if (!u || state.updating) {
    if (!u) $("update-toast").hidden = true;
    return;
  }
  $("update-pill-text").textContent = `Update to ${u.tag}`;
  pill.title = `You're on v${state.app.version}`;
  $("toast-title").textContent = `Silk ${u.tag} is out`;
  if ($("update-toast").hidden && dismissedTag() !== u.tag) $("update-toast").hidden = false;
}

function setUpdating(on, note) {
  state.updating = on;
  const pill = $("update-pill");
  pill.classList.toggle("busy", on);
  pill.disabled = on;
  $("update-pill-text").textContent = on ? "Updating…" : `Update to ${(state.app.update || {}).tag || ""}`;
  for (const id of ["toast-update", "update-now"]) {
    $(id).disabled = on;
    $(id).textContent = on ? "Updating…" : "Update now";
  }
  $("toast-sub").textContent = note;
  $("msg-update").textContent = note;
}

async function startUpdate() {
  if (state.updating) return;
  setUpdating(true, "Downloading the new version. Silk reopens by itself when it's done.");
  try {
    await post("/api/update");
  } catch (err) {
    setUpdating(false, `Couldn't update: ${err.message}.`);
    $("update-toast").hidden = false;
  }
}

$("update-now").addEventListener("click", startUpdate);
$("update-pill").addEventListener("click", startUpdate);
$("toast-update").addEventListener("click", startUpdate);
$("toast-notes").addEventListener("click", () => {
  const u = state.app && state.app.update;
  if (u) post("/api/open-release", { url: u.url }).catch(() => {});
});
$("toast-close").addEventListener("click", () => {
  $("update-toast").hidden = true;
  const u = state.app && state.app.update;
  try {
    if (u) localStorage.setItem("silk-dismissed-update", u.tag);
  } catch {}
});

$("log-search").addEventListener("input", (e) => {
  state.logQuery = e.target.value.trim().toLowerCase();
  for (const row of $("log").children) {
    row.classList.toggle("no-match", !!state.logQuery && !row.textContent.toLowerCase().includes(state.logQuery));
  }
});

$("btn-resume").addEventListener("click", async (e) => {
  const button = e.currentTarget;
  button.disabled = true;
  try {
    await post("/api/resume");
  } catch (err) {
    $("resume-text").textContent = err.message;
  }
  button.disabled = false;
  refresh();
});

$("btn-discard").addEventListener("click", async () => {
  await post("/api/resume/discard").catch(() => {});
  refresh();
});

$("export-ids").addEventListener("click", () => {
  const link = el("a", { href: `/api/ids/export?t=${encodeURIComponent(token)}`, download: "silk-ids.json" });
  document.body.append(link);
  link.click();
  link.remove();
});

$("import-ids").addEventListener("click", () => $("import-file").click());
$("import-file").addEventListener("change", async (e) => {
  const file = e.target.files[0];
  e.target.value = "";
  if (!file) return;
  try {
    const res = await api("/api/ids/import", { method: "POST", body: await file.text() });
    $("msg-data").textContent = `Imported ${res.added} new ids.`;
  } catch (err) {
    $("msg-data").textContent = `Couldn't import: ${err.message}`;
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
  return "Saved. Restart Silk, then Studio, to use the new port.";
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
$("btn-cancel").addEventListener("click", () => post("/api/run/cancel").catch(() => refresh()));
$("btn-retry").addEventListener("click", async (e) => {
  const button = e.currentTarget;
  button.disabled = true;
  button.textContent = "Retrying…";
  try {
    await post("/api/run/retry");
  } catch (err) {
    button.textContent = err.message;
  }
  button.disabled = false;
});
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
