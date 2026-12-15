// Ferry dashboard. Plain JS, no build step: the binary embeds this file.
"use strict";

const TOKEN = document.querySelector('meta[name="ferry-token"]').content;
const ICONS = "/static/icons.svg";
const $ = (sel, root = document) => root.querySelector(sel);
const $$ = (sel, root = document) => [...root.querySelectorAll(sel)];

let cfg = null, status = null, lastRun = null, prefsCache = null;
const logLines = [];

// ---------- helpers ----------
async function api(method, path, body, raw) {
  const opt = { method, headers: { "X-Ferry-Token": TOKEN }, credentials: "same-origin" };
  if (body !== undefined) {
    opt.body = raw ? body : JSON.stringify(body);
    if (!raw) opt.headers["Content-Type"] = "application/json";
  }
  const r = await fetch(path, opt);
  const j = await r.json().catch(() => ({}));
  if (!r.ok) throw new Error(j.error || r.statusText);
  return j;
}
function toast(msg, isErr) {
  const t = $("#toast");
  t.textContent = msg;
  t.className = isErr ? "err" : "";
  t.style.display = "block";
  clearTimeout(toast.h);
  toast.h = setTimeout(() => (t.style.display = "none"), isErr ? 9000 : 5000);
}
function esc(s) {
  return String(s ?? "").replace(/[&<>"']/g, c => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));
}
const icon = (name, cls = "i") => `<svg class="${cls}" aria-hidden="true"><use href="${ICONS}#${name}"/></svg>`;
const isSet = t => t && !t.startsWith("0001");
function when(t) { return isSet(t) ? new Date(t).toLocaleString() : "never"; }
function ago(t) {
  if (!isSet(t)) return "never";
  const s = (Date.now() - new Date(t)) / 1000;
  if (s < 60) return "just now";
  if (s < 3600) return `${Math.round(s / 60)} min ago`;
  if (s < 86400) return `${Math.round(s / 3600)} h ago`;
  return `${Math.round(s / 86400)} d ago`;
}
// nextWindow returns the next run for a daily "HH:MM[:SS]" window, or null
// for systemd calendar expressions.
function nextWindow(w) {
  const m = /^(\d{1,2}):(\d{2})(?::(\d{2}))?$/.exec((w || "00:00:00").trim());
  if (!m) return null;
  const d = new Date();
  d.setHours(+m[1], +m[2], +(m[3] || 0), 0);
  if (d <= new Date()) d.setDate(d.getDate() + 1);
  return d;
}
function fmtNext(w) {
  const d = nextWindow(w);
  if (!d) return w;
  const today = new Date().toDateString() === d.toDateString();
  return (today ? "today " : "tomorrow ") + d.toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" });
}
const browserName = id => (status?.browsers || []).find(b => b.id === id)?.name || id;
const KNOWN_COLORS = ["firefox", "librewolf", "chrome", "chromium", "brave", "edge", "vivaldi", "opera"];
const bAttr = id => `data-browser="${KNOWN_COLORS.includes(id) ? esc(id) : "other"}"`;
const mono = (id, name, cls = "mono") => `<span class="${cls}" ${bAttr(id)} aria-hidden="true">${esc((name || id || "?")[0].toUpperCase())}</span>`;

// cfg paths such as "Bookmarks.Enabled"
function getPath(o, p) { return p.split(".").reduce((a, k) => (a == null ? a : a[k]), o); }
function setPath(o, p, v) { const ks = p.split("."); const last = ks.pop(); ks.reduce((a, k) => a[k], o)[last] = v; }

// ---------- routing ----------
const TITLES = { home: "Dashboard", browsers: "Browsers", bookmarks: "Bookmarks", cookies: "Cookies", prefs: "Browser settings",
  extensions: "Extensions", remotes: "Online sources", schedule: "Schedule", activity: "Activity log", settings: "All settings" };
function route() {
  let r = location.hash.replace(/^#\/?/, "") || "home";
  if (!TITLES[r]) r = "home";
  $$(".view").forEach(v => (v.hidden = v.dataset.view !== r));
  $$(".side nav a").forEach(a => a.classList.toggle("active", a.dataset.route === r));
  $$(".side nav a").forEach(a => a.dataset.route === r ? a.setAttribute("aria-current", "page") : a.removeAttribute("aria-current"));
  $("#title").textContent = TITLES[r];
  document.title = r === "home" ? "Ferry" : `${TITLES[r]} · Ferry`;
  $("#side").classList.remove("open");
  $("#menuBtn").setAttribute("aria-expanded", "false");
  if (r === "extensions") loadExtensions();
  if (r === "remotes") loadRemotes();
  if (r === "prefs" || r === "settings") loadPrefs();
  renderLogs();
}

// ---------- data ----------
async function load() {
  [status, cfg] = await Promise.all([api("GET", "/api/status"), api("GET", "/api/config")]);
  cfg.Browsers ||= []; cfg.Remotes ||= [];
  render();
}
async function saveConfig(msg) {
  try {
    cfg = await api("PUT", "/api/config", cfg);
    cfg.Browsers ||= []; cfg.Remotes ||= [];
    toast(msg || "Saved");
    $$("[data-manual] [data-dirty]").forEach(el => delete el.dataset.dirty);
    status = await api("GET", "/api/status");
    render();
  } catch (e) {
    toast("Error: " + e.message, true);
    load();
  }
}

// ---------- rendering ----------
function render() {
  if (!status || !cfg) return;
  const s = status.state;
  const errs = status.browsers.filter(b => b.status === "error");
  $("#ver").textContent = `${status.version}`;
  const p = $("#pending");
  p.innerHTML = s.pending ? `${icon("clock")}changes pending` : `${icon("check")}up to date`;
  p.className = "pill " + (s.pending ? "pending" : "ok");

  renderHero(s, errs);
  renderStats(s);
  renderBrowserCards();
  renderFeatures();
  renderBrowserTables();
  renderCfgFields();
  renderService();
  $$("[data-cfgpath]").forEach(el => (el.textContent = "Saved to " + status.configPath));
  $$("[data-status]").forEach(el => (el.innerHTML = `
    <div>Last check: <b>${when(s.lastCheck)}</b></div>
    <div>Last sync: <b>${when(s.lastSync)}</b></div>
    <div>Result: ${esc(s.lastResult || "–")}</div>
    <div>Window: ${esc(status.window)} · service ${status.serviceInstalled ? "installed" : "not installed"}</div>
    ${s.pending ? `<div>Pending since ${when(s.pendingSince)}; next run in the maintenance window.</div>` : ""}`));
  renderLastRun();
}

function renderHero(s, errs) {
  const hero = $("#hero");
  let state = "ok", title = "Everything is in sync", ic = "check-circled";
  if (!status.browsers.length) { state = "pending"; title = "Add a browser to get started"; ic = "info-circled"; }
  else if (errs.length) { state = "error"; title = `${errs.length === 1 ? browserName(errs[0].id) + " needs" : errs.length + " browsers need"} attention`; ic = "exclamation-triangle"; }
  else if (s.pending) { state = "pending"; title = "Changes waiting for the next window"; ic = "clock"; }
  hero.dataset.state = state;
  $("#heroIcon").setAttribute("href", `${ICONS}#${ic}`);
  $("#heroTitle").textContent = title;
  const parts = [`Last sync ${ago(s.lastSync)}`, `last check ${ago(s.lastCheck)}`];
  if (s.pending) parts.push(`next run ${fmtNext(cfg.Schedule.MaintenanceWindow)}`);
  $("#heroSub").textContent = parts.join(" · ");
}

function renderStats(s) {
  const found = status.browsers.filter(b => b.installed).length;
  const tiles = [
    ["globe", "Browsers", `${found} of ${status.browsers.length} found`],
    ["update", "Last sync", ago(s.lastSync)],
    ["calendar", s.pending ? "Next run" : "Maintenance window", s.pending ? fmtNext(cfg.Schedule.MaintenanceWindow) : (cfg.Schedule.MaintenanceWindow || "00:00:00")],
    [status.serviceInstalled ? "timer" : "exclamation-triangle", "Background service", status.serviceInstalled ? "Installed" : "Not installed", !status.serviceInstalled],
  ];
  $("#stats").innerHTML = tiles.map(([ic, label, val, warn]) =>
    `<div class="stat"><span class="ico ${warn ? "warn" : ""}">${icon(ic)}</span><div style="min-width:0"><small>${label}</small><b title="${esc(val)}">${esc(val)}</b></div></div>`).join("");
}

function statusPill(b) {
  if (!b.status) return "";
  const ic = { ok: "check", error: "cross-circled", deferred: "clock", pending: "clock", skipped: "dot-filled" }[b.status] || "dot-filled";
  return `<span class="pill ${esc(b.status)}" title="${esc(b.message)}">${icon(ic)}${esc(b.status)}</span>`;
}

function renderBrowserCards() {
  const el = $("#bcards");
  if (!status.browsers.length) {
    el.innerHTML = `<div class="empty">No browsers configured yet. <a href="#/browsers">Add one</a>.</div>`;
    return;
  }
  el.innerHTML = status.browsers.map(b => `
    <div class="bcard ${b.enabled ? "" : "off"}" ${bAttr(b.id)}>
      <div class="head">${mono(b.id, b.name)}
        <div style="min-width:0"><div class="name">${esc(b.name || b.id)}</div>
        <div class="sub">${b.installed ? (b.running ? "Running" : "Installed") : "Not found on this system"}</div></div>
      </div>
      <div class="meta">
        ${b.primary ? `<span class="pill primary">${icon("star-filled")}primary</span>` : ""}
        ${b.enabled ? "" : `<span class="pill">disabled</span>`}
        ${b.running ? `<span class="pill" title="Ferry waits until the browser is closed">${icon("dot-filled")}open</span>` : ""}
        ${statusPill(b)}
      </div>
      <div class="foot"><span>Priority ${b.priority || "auto"}</span><span title="${esc(when(b.lastSync))}">Synced ${ago(b.lastSync)}</span></div>
    </div>`).join("");
}

function renderFeatures() {
  const domains = (cfg.Cookies.Domains || []).length;
  const props = prefsCache ? prefsCache.length : status.state.prefProposals || 0;
  const feats = [
    ["bookmarks", "bookmark", "Bookmarks", "Bookmarks.Enabled",
      cfg.Bookmarks.Mode === "full" ? "Full sync: same bookmarks everywhere." : `Imported into “${cfg.Bookmarks.ImportFolder || "Imported ${BROWSER}"}”.`],
    ["cookies", "cookie", "Cookies", "Cookies.Enabled",
      cfg.Cookies.Enabled ? `${domains} site${domains === 1 ? "" : "s"}${cfg.Cookies.AutoCommon ? " plus common sign-ins" : ""}.` : "Opt-in. Stay signed in across browsers."],
    ["prefs", "mixer-horizontal", "Browser settings", "Prefs.Enabled",
      cfg.Prefs.Enabled ? `${props} proposal${props === 1 ? "" : "s"} to review.` : "Compare settings between browsers."],
    ["extensions", "component-1", "Extensions", "Extensions.Enabled",
      cfg.Extensions.Enabled ? "Matching extensions by name." : "Match extensions across browsers."],
  ];
  $("#features").innerHTML = feats.map(([route, ic, name, path, desc]) => {
    const on = !!getPath(cfg, path);
    return `<div class="feature ${on ? "" : "off"}">
      <div class="top-row"><span class="fi">${icon(ic)}</span>
        <input type="checkbox" class="switch" data-cfg="${path}" aria-label="${name}" ${on ? "checked" : ""}></div>
      <h4>${name}</h4><p>${esc(desc)}</p>
      <a class="link" href="#/${route}">Settings ${icon("arrow-right")}</a></div>`;
  }).join("");
}

function renderBrowserTables() {
  const rows = status.browsers.map((b, i) => `
    <tr ${bAttr(b.id)}>
      <td><span class="bname">${mono(b.id, b.name, "mono sm")}${esc(b.name || b.id)}</span>
        ${b.primary ? `<span class="pill primary">${icon("star-filled")}primary</span>` : ""} ${b.running ? '<span class="pill">running</span>' : ""}</td>
      <td class="path">${b.installed ? esc(b.profile) : "not found"}</td>
      <td><input type="number" min="0" max="100" value="${b.priority}" data-bi="${i}" data-bf="Priority" aria-label="Priority"></td>
      <td><input type="checkbox" ${b.enabled ? "checked" : ""} data-bi="${i}" data-bf="Enabled" aria-label="Enabled"></td>
      <td>${statusPill(b)}</td>
      <td class="muted">${when(b.lastSync)}</td>
      <td><button class="icon-btn danger" type="button" data-remove="${i}" title="Remove ${esc(b.name || b.id)}" aria-label="Remove">${icon("trash")}</button></td>
    </tr>`).join("") || `<tr><td colspan="7" class="muted">No browsers configured.</td></tr>`;
  $$("[data-browsers]").forEach(el => (el.innerHTML = rows));
  const configured = new Set(cfg.Browsers.map(b => b.ID));
  const opts = status.known.filter(k => !configured.has(k))
    .map(k => `<option value="${k}">${k}${status.detected.includes(k) ? "" : " (not found)"}</option>`).join("");
  $$("[data-add-browser]").forEach(el => (el.innerHTML = opts));
  const prim = `<option value="">Automatic (priority, then system default)</option>` +
    cfg.Browsers.map(b => `<option value="${b.ID}">${esc(browserName(b.ID))}</option>`).join("");
  $$("[data-primary-select]").forEach(el => { if (!el.dataset.dirty && document.activeElement !== el) el.innerHTML = prim; });
}

// renderCfgFields fills every [data-cfg] control from cfg, skipping ones the
// user is editing.
function renderCfgFields() {
  $$("[data-cfg]").forEach(el => {
    if (el.dataset.dirty || document.activeElement === el) return;
    const v = getPath(cfg, el.dataset.cfg);
    if (el.type === "checkbox") el.checked = !!v;
    else if (el.dataset.type === "list") el.value = (v || []).join(", ");
    else el.value = v ?? "";
  });
}
function readField(el) {
  if (el.type === "checkbox") return el.checked;
  if (el.dataset.type === "list") return el.value.split(",").map(s => s.trim()).filter(Boolean);
  return el.value;
}

function renderService() {
  const on = status.serviceInstalled;
  $("#svcCard").innerHTML = `
    <div class="section-head tight"><h3>Background service</h3><span class="pill ${on ? "ok" : "pending"}">${icon(on ? "check" : "exclamation-triangle")}${on ? "installed" : "not installed"}</span></div>
    <p class="muted">${on ? `Timer: <code>${esc(status.window)}</code>. ` : ""}Install or update it with <code>ferry service install</code>; remove it with <code>ferry service uninstall</code>.</p>
    <div>Last check: <b>${when(status.state.lastCheck)}</b> · Last sync: <b>${when(status.state.lastSync)}</b></div>`;
}

function renderLastRun() {
  const el = $("#lastRun");
  if (!lastRun) {
    const r = status.state.lastResult;
    el.innerHTML = r ? `<div>${esc(r)}</div><div class="muted">${when(status.state.lastSync)}</div>` : "No sync has run yet.";
    return;
  }
  const { dry, report, error, at } = lastRun;
  const acts = report.Actions || [], def = report.Deferred || [];
  el.innerHTML = `<div class="muted">${dry ? "Dry run" : "Sync"} at ${at.toLocaleTimeString()}</div>
    ${acts.length ? `<ul class="run-list">${acts.map(a => `<li>${esc(a)}</li>`).join("")}</ul>` : "<div>Nothing to do.</div>"}
    ${def.length ? `<p><span class="pill deferred">${icon("clock")}deferred</span> ${def.map(id => esc(browserName(id))).join(", ")} (open; Ferry waits until closed)</p>` : ""}
    ${error ? `<p><span class="pill error">${icon("cross-circled")}error</span> ${esc(error)}</p>` : ""}`;
}

// ---------- prefs & extensions ----------
async function loadPrefs() {
  const els = $$("[data-prefs]");
  try {
    const ps = await api("GET", "/api/prefs");
    prefsCache = ps || [];
    const html = prefsCache.length
      ? `<table class="tbl"><thead><tr><th>Setting</th><th>Browser</th><th>Current</th><th>Proposed</th></tr></thead><tbody>` +
        prefsCache.map(p => `<tr><td>${esc(p.setting)}</td><td><span class="bname" ${bAttr(p.target)}><span class="swatch"></span>${esc(browserName(p.target))}</span></td><td>${esc(JSON.stringify(p.from))}</td><td>${esc(JSON.stringify(p.to))}</td></tr>`).join("") + "</tbody></table>"
      : "No differences.";
    els.forEach(el => (el.innerHTML = html));
    if (cfg) renderFeatures();
  } catch (e) { els.forEach(el => (el.textContent = e.message)); }
}

async function loadExtensions() {
  const el = $("#extList");
  try {
    const list = await api("GET", "/api/extensions");
    el.innerHTML = list.map(b => `
      <div class="card" ${bAttr(b.id)}>
        <div class="section-head tight"><h3 class="bname">${mono(b.id, b.name, "mono sm")}${esc(b.name || b.id)}</h3>
          ${b.primary ? `<span class="pill primary">${icon("star-filled")}primary</span>` : ""}</div>
        ${b.error ? `<p class="muted">${esc(b.error)}</p>` : ""}
        ${(b.missing || []).length ? `<p class="muted"><b>Missing from the primary (${b.missing.length})</b></p><ul>` +
          b.missing.map(m => `<li><span>${esc(m.name)}</span><a class="link" href="${esc(m.url)}" target="_blank" rel="noopener noreferrer">Find ${icon("external-link")}</a></li>`).join("") + "</ul>" : ""}
        <p class="muted"><b>Installed (${(b.extensions || []).length})</b></p>
        <ul>${(b.extensions || []).map(x => `<li><span>${esc(x.name)}</span><span class="muted">${esc(x.version)}${x.enabled ? "" : " · off"}</span></li>`).join("") || "<li class='muted'>None</li>"}</ul>
      </div>`).join("") || `<p class="muted">No browsers found.</p>`;
  } catch (e) { el.innerHTML = `<p class="muted">${esc(e.message)}</p>`; }
}

// ---------- online sources (remotes) ----------
let remotes = [], editingRemote = null;
const REMOTE_TYPES = { linkding: "linkding", nextcloud: "Nextcloud Bookmarks", karakeep: "Karakeep", linkwarden: "Linkwarden", xbel: "Floccus XBEL (WebDAV)" };
const DIRS = { pull: "Pull", push: "Push", both: "Pull + push" };

async function loadRemotes() {
  try {
    remotes = (await api("GET", "/api/remotes")).remotes || [];
    renderRemotes();
  } catch (e) { $("#remoteRows").innerHTML = `<tr><td colspan="7" class="muted">${esc(e.message)}</td></tr>`; }
}
function renderRemotes() {
  $("#remoteRows").innerHTML = remotes.map(r => {
    const st = r.state || {};
    const cred = r.credential === "missing"
      ? `<span class="pill pending" title="Set it below, or ${esc(r.envName)} in .env">${icon("exclamation-triangle")}missing</span>`
      : `<span class="pill ok">${icon("lock-closed")}${esc(r.credential)}</span>`;
    const counts = [st.pulled ? `${st.pulled} pulled` : "", st.pushed ? `${st.pushed} pushed` : ""].filter(Boolean).join(", ");
    return `<tr>
      <td><b>${esc(r.ID)}</b> <span class="muted">${esc(REMOTE_TYPES[r.Type] || r.Type)}</span><div class="path">${esc(r.URL)}</div></td>
      <td>${esc(DIRS[r.Direction] || r.Direction)}${r.Direction !== "push" ? `<div class="muted">into “${esc(r.folderName)}”</div>` : ""}</td>
      <td><input type="checkbox" ${r.Enabled ? "checked" : ""} data-remote-enable="${esc(r.ID)}" aria-label="Enabled"></td>
      <td>${cred}</td>
      <td>${statusPill({ status: st.status, message: st.message })}${counts ? `<div class="muted">${esc(counts)}</div>` : ""}</td>
      <td class="muted">${when(st.lastSync)}</td>
      <td class="nowrap">
        <button class="icon-btn" type="button" data-remote-act="test" data-id="${esc(r.ID)}" title="Test connection" aria-label="Test">${icon("lightning-bolt")}</button>
        <button class="icon-btn" type="button" data-remote-act="sync" data-id="${esc(r.ID)}" title="Sync this source now" aria-label="Sync">${icon("update")}</button>
        <button class="icon-btn" type="button" data-remote-act="edit" data-id="${esc(r.ID)}" title="Edit" aria-label="Edit">${icon("gear")}</button>
        <button class="icon-btn danger" type="button" data-remote-act="remove" data-id="${esc(r.ID)}" title="Remove" aria-label="Remove">${icon("trash")}</button>
      </td></tr>`;
  }).join("") || `<tr><td colspan="7" class="muted">No sources yet. Add one below.</td></tr>`;
}
function remoteFormTypeChanged() {
  const t = $("#remoteForm").Type.value;
  $$("#remoteForm [data-for]").forEach(el => (el.hidden = !el.dataset.for.split(" ").includes(t)));
  $("#remoteForm").URL.placeholder = t === "xbel" ? "https://dav.example.org/bookmarks.xbel" : "https://links.example.org";
}
function editRemote(id) {
  const f = $("#remoteForm"), r = cfg.Remotes.find(x => x.ID === id);
  if (!r) return;
  editingRemote = id;
  for (const k of ["ID", "Type", "URL", "Username", "Direction", "Folder", "Target"]) f[k].value = r[k] || "";
  f.Tags.value = (r.Tags || []).join(", ");
  f.Enabled.checked = !!r.Enabled;
  f.ID.readOnly = true;
  f.secret.value = "";
  f.secret.placeholder = "leave empty to keep the stored one";
  $("#remoteFormTitle").textContent = "Edit " + id;
  $("#remoteSubmit").textContent = "Save changes";
  $("#remoteCancel").hidden = false;
  remoteFormTypeChanged();
  f.scrollIntoView({ behavior: "smooth", block: "start" });
}
function resetRemoteForm() {
  const f = $("#remoteForm");
  f.reset();
  editingRemote = null;
  f.ID.readOnly = false;
  f.secret.placeholder = "stored in the system keyring";
  $("#remoteFormTitle").textContent = "Add a source";
  $("#remoteSubmit").textContent = "Add source";
  $("#remoteCancel").hidden = true;
  remoteFormTypeChanged();
}
async function submitRemote(e) {
  e.preventDefault();
  const f = e.target;
  const r = {
    ID: f.ID.value.trim(), Type: f.Type.value, URL: f.URL.value.trim(), Enabled: f.Enabled.checked,
    Username: f.Username.value.trim(), Direction: f.Direction.value, Folder: f.Folder.value.trim(), Target: f.Target.value.trim(),
    Tags: f.Tags.value.split(",").map(s => s.trim()).filter(Boolean),
  };
  const prev = JSON.parse(JSON.stringify(cfg.Remotes || []));
  cfg.Remotes = cfg.Remotes || [];
  const i = cfg.Remotes.findIndex(x => x.ID === (editingRemote || r.ID));
  if (!editingRemote && i >= 0) { toast(`A source named “${r.ID}” already exists`, true); return; }
  if (i >= 0) cfg.Remotes[i] = r; else cfg.Remotes.push(r);
  try {
    cfg = await api("PUT", "/api/config", cfg);
    cfg.Browsers ||= []; cfg.Remotes ||= [];
  } catch (err) { cfg.Remotes = prev; toast("Error: " + err.message, true); return; }
  const secret = f.secret.value;
  f.secret.value = "";
  if (secret) {
    try { await api("PUT", `/api/remotes/${encodeURIComponent(r.ID)}/secret`, { secret }); }
    catch (err) { toast(`Saved ${r.ID}, but the token was not stored: ${err.message}`, true); resetRemoteForm(); loadRemotes(); return; }
  }
  toast(editingRemote ? `Saved ${r.ID}` : `Added ${r.ID}. Use the lightning button to test it.`);
  resetRemoteForm();
  loadRemotes();
}
async function remoteAction(btn) {
  const id = btn.dataset.id, act = btn.dataset.remoteAct;
  if (act === "edit") return editRemote(id);
  if (act === "remove") {
    cfg.Remotes = cfg.Remotes.filter(x => x.ID !== id);
    try {
      cfg = await api("PUT", "/api/config", cfg);
      cfg.Browsers ||= []; cfg.Remotes ||= [];
      await api("DELETE", `/api/remotes/${encodeURIComponent(id)}/secret`).catch(() => {});
      toast(`Removed ${id}. Its folder stays in your browsers until you delete it.`);
    } catch (e) { toast("Error: " + e.message, true); }
    if (editingRemote === id) resetRemoteForm();
    return loadRemotes();
  }
  btn.disabled = true; btn.classList.add("busy");
  try {
    if (act === "test") {
      const r = await api("POST", `/api/remotes/${encodeURIComponent(id)}/test`);
      toast(r.ok ? `${id}: connected` : `${id}: ${r.error}`, !r.ok);
    } else if (act === "sync") {
      await runRemoteSync(id);
    }
  } catch (e) { toast(e.message, true); }
  finally { btn.disabled = false; btn.classList.remove("busy"); }
}
async function runRemoteSync(id) {
  toast(id ? `Syncing ${id}…` : "Syncing online sources…");
  const r = await api("POST", "/api/remotes/sync" + (id ? "?id=" + encodeURIComponent(id) : ""));
  lastRun = { dry: false, report: r.report || {}, error: r.error, at: new Date() };
  const n = (lastRun.report.Actions || []).length;
  toast((n ? `${n} action${n === 1 ? "" : "s"}` : "Nothing to do") + (r.error ? "\nErrors: " + r.error : ""), !!r.error);
  await Promise.all([loadRemotes(), load()]);
}
$("#remoteForm").addEventListener("submit", submitRemote);
$("#remoteForm").Type.addEventListener("change", remoteFormTypeChanged);
remoteFormTypeChanged();

// ---------- log ----------
function renderLogs() {
  $$("[data-log]").forEach(el => {
    if (el.closest(".view")?.hidden) return;
    const n = +el.dataset.log;
    const lines = n ? logLines.slice(-n) : logLines;
    const atBottom = el.scrollTop + el.clientHeight >= el.scrollHeight - 10;
    el.innerHTML = lines.map(l => {
      const m = /level=(\w+)/.exec(l);
      return m ? `<span class="lv-${esc(m[1])}">${esc(l)}</span>` : esc(l);
    }).join("\n");
    if (atBottom || n) el.scrollTop = el.scrollHeight;
  });
}
function streamLog() {
  const es = new EventSource("/api/logs");
  let pendingRender = false;
  es.onmessage = ev => {
    logLines.push(ev.data);
    if (logLines.length > 3000) logLines.splice(0, logLines.length - 2000);
    if (!pendingRender) { pendingRender = true; requestAnimationFrame(() => { pendingRender = false; renderLogs(); }); }
  };
}

// ---------- actions ----------
async function withBusy(btn, fn) {
  const all = $$(`[data-act="${btn?.dataset.act}"]`);
  all.forEach(b => { b.disabled = true; b.classList.add("busy"); });
  try { await fn(); } finally { all.forEach(b => { b.disabled = false; b.classList.remove("busy"); }); }
}
async function doCheck() {
  try { const r = await api("POST", "/api/check"); toast(r.changed ? "Changes detected: sync scheduled for the maintenance window" : "No changes"); await load(); }
  catch (e) { toast("Check failed: " + e.message, true); }
}
async function doSync(dry) {
  toast(dry ? "Dry run…" : "Syncing…");
  try {
    const r = await api("POST", "/api/sync" + (dry ? "?dryRun=1" : ""));
    lastRun = { dry, report: r.report || {}, error: r.error, at: new Date() };
    const n = (lastRun.report.Actions || []).length;
    toast((dry ? "Dry run: " : "Sync: ") + (n ? `${n} action${n === 1 ? "" : "s"}` : "nothing to do") + (r.error ? "\nErrors: " + r.error : ""), !!r.error);
    await load(); loadPrefs();
  } catch (e) { toast("Sync failed: " + e.message, true); }
}
function addBrowser(btn) {
  const sel = btn.parentElement.querySelector("[data-add-browser]");
  const id = sel && sel.value; if (!id) return;
  cfg.Browsers.push({ ID: id, Profile: "", Priority: 0, Enabled: true });
  saveConfig("Added " + id);
}

document.addEventListener("click", e => {
  const act = e.target.closest("[data-act]");
  if (act) {
    const a = act.dataset.act;
    if (a === "check") withBusy(act, doCheck);
    else if (a === "dry") withBusy(act, () => doSync(true));
    else if (a === "sync") withBusy(act, () => doSync(false));
    else if (a === "add-browser") addBrowser(act);
    else if (a === "import") $("#importFile").click();
    else if (a === "prefs") withBusy(act, loadPrefs);
    else if (a === "remote-sync-all") withBusy(act, () => runRemoteSync("").catch(e => toast(e.message, true)));
    else if (a === "remote-cancel") resetRemoteForm();
    return;
  }
  const ra = e.target.closest("[data-remote-act]");
  if (ra) { remoteAction(ra); return; }
  const rm = e.target.closest("[data-remove]");
  if (rm) {
    const i = +rm.dataset.remove, id = cfg.Browsers[i].ID;
    cfg.Browsers.splice(i, 1);
    if (cfg.General.Primary === id) cfg.General.Primary = "";
    saveConfig("Removed " + id);
  }
});

document.addEventListener("change", e => {
  const el = e.target;
  if (el.closest("#remoteForm")) return;
  if (el.dataset.remoteEnable !== undefined) {
    const r = cfg.Remotes.find(x => x.ID === el.dataset.remoteEnable);
    if (r) { r.Enabled = el.checked; saveConfig(`${r.ID} ${el.checked ? "enabled" : "disabled"}`).then(loadRemotes); }
    return;
  }
  if (el.dataset.bi !== undefined) {
    cfg.Browsers[+el.dataset.bi][el.dataset.bf] = el.type === "checkbox" ? el.checked : +el.value;
    saveConfig();
    return;
  }
  if (el.id === "importFile") { importCfg(el); return; }
  if (!el.dataset.cfg) return;
  if (el.closest("[data-manual]")) { el.dataset.dirty = "1"; return; }
  setPath(cfg, el.dataset.cfg, readField(el));
  saveConfig(el.dataset.cfg.startsWith("Schedule.") ? "Saved. Run `ferry service install` to apply the new schedule." : "Saved");
});
document.addEventListener("input", e => { if (e.target.closest("[data-manual]") && e.target.dataset.cfg) e.target.dataset.dirty = "1"; });

$("#optForm").addEventListener("submit", e => {
  e.preventDefault();
  $$("[data-cfg]", e.target).forEach(el => setPath(cfg, el.dataset.cfg, readField(el)));
  saveConfig("Options saved. Re-run `ferry service install` if you changed the maintenance window.");
});

async function importCfg(input) {
  const f = input.files[0]; if (!f) return;
  try { cfg = await api("POST", "/api/import", await f.text(), true); toast("Preferences imported"); load(); }
  catch (e) { toast("Import failed: " + e.message, true); }
  input.value = "";
}

// ---------- theme & menu ----------
const THEMES = [["auto", "Auto theme", "half-2"], ["light", "Light theme", "sun"], ["dark", "Dark theme", "moon"]];
function applyTheme(t) {
  if (t === "auto") delete document.documentElement.dataset.theme; else document.documentElement.dataset.theme = t;
  const [, label, ic] = THEMES.find(x => x[0] === t);
  $("#themeBtn").innerHTML = `${icon(ic)}<span>${label}</span>`;
}
let theme = "auto";
try { theme = localStorage.getItem("ferry-theme") || "auto"; } catch (e) {}
if (!THEMES.some(x => x[0] === theme)) theme = "auto";
applyTheme(theme);
$("#themeBtn").addEventListener("click", () => {
  theme = THEMES[(THEMES.findIndex(x => x[0] === theme) + 1) % THEMES.length][0];
  try { localStorage.setItem("ferry-theme", theme); } catch (e) {}
  applyTheme(theme);
});
$("#menuBtn").addEventListener("click", () => {
  const open = $("#side").classList.toggle("open");
  $("#menuBtn").setAttribute("aria-expanded", String(open));
});

window.addEventListener("hashchange", route);
route();
load().catch(e => toast(e.message, true));
loadPrefs();
streamLog();
setInterval(() => load().catch(() => {}), 15000);
