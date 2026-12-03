// Reachport Desk — the program's window.
// There is no server and no page here: the window host binds `window.rp` before
// this script runs, and every call lands on the same Desk method the Telegram
// buttons use. One behaviour, not two.

const $ = (id) => document.getElementById(id);
const el = {
  setup: $("setup"), dash: $("dash"), pageTitle: $("page-title"), pageSub: $("page-sub"), linkChip: $("link-chip"), linkText: $("link-text"),
  hostChip: $("host-chip"), verChip: $("ver-chip"), tgLink: $("tg-link"), footVer: $("foot-ver"),
  pairBanner: $("pair-banner"), pairCode: $("pair-code"), pairLeft: $("pair-left"),
batPct: $("bat-pct"), batState: $("bat-state"), batBar: $("bat-bar"),
  cpu: $("cpu"), cpuBar: $("cpu-bar"), ram: $("ram"), ramBar: $("ram-bar"),
  disk: $("disk"), diskBar: $("disk-bar"), uptime: $("uptime"),
  kvBot: $("kv-bot"), kvOwner: $("kv-owner"), kvConn: $("kv-conn"), tgOpen: $("tg-open"),
  activity: $("activity"), appsBody: $("apps-body"), appsCount: $("apps-count"),
  bright: $("bright"), brightOut: $("bright-out"),
  closeTimeout: $("close-timeout"), neverClose: $("never-close"), autostart: $("autostart"),
  settingsForm: $("settings-form"), tokenForm: $("token-form"), token: $("token"),
  connect: $("connect"), setupError: $("setup-error"), openForm: $("open-form"), openName: $("open-name"),
  confirm: $("confirm"), confirmTitle: $("confirm-title"), confirmBody: $("confirm-body"),
  confirmYes: $("confirm-yes"), confirmNo: $("confirm-no"),
  shot: $("shot"), shotImg: $("shot-img"), shotTime: $("shot-time"), shotClose: $("shot-close"),
  toasts: $("toasts"),
};

let state = null;
let pairLeft = 0;
let pendingPower = null;
let settingsDirty = false;

// ---------- the program ----------

const rp = window.rp || {};

async function call(name, ...args) {
  const fn = rp[name];
  if (typeof fn !== "function") {
    throw new Error("This window is not connected to the program.");
  }
  try {
    return await fn(...args);
  } catch (err) {
    const text = typeof err === "string" ? err : (err && err.message) || "";
    throw new Error(text || "The program could not do that.");
  }
}

const api = {
  state: () => call("state"),
  apps: () => call("apps"),
  do: async (action, arg = "") => {
    const message = await call("do", action, arg);
    return { message: typeof message === "string" ? message : "" };
  },
  settings: (settings) => call("settings", settings),
  token: (token) => call("token", token),
  screenshot: () => call("screenshot"),
};

function toast(text, kind = "ok") {
  const t = document.createElement("div");
  t.className = `toast ${kind}`;
  const dot = document.createElement("span");
  dot.className = "dot";
  const label = document.createElement("span");
  label.textContent = text;
  t.append(dot, label);
  el.toasts.append(t);
  setTimeout(() => t.remove(), kind === "error" ? 6000 : 3600);
}

function duration(sec) {
  sec = Math.max(0, Math.round(sec));
  const d = Math.floor(sec / 86400);
  const h = Math.floor((sec % 86400) / 3600);
  const m = Math.floor((sec % 3600) / 60);
  if (d > 0) return `${d}d ${h}h ${m}m`;
  if (h > 0) return `${h}h ${m}m`;
  if (m > 0) return `${m}m`;
  return `${sec}s`;
}

function clock(iso) {
  const d = new Date(iso);
  return d.toLocaleTimeString([], { hour: "2-digit", minute: "2-digit", second: "2-digit", hour12: false });
}

function setText(node, value) {
  if (node.textContent !== value) node.textContent = value;
}

function setWidth(node, pct) {
  const w = Math.max(0, Math.min(100, pct)) + "%";
  if (node.style.width !== w) node.style.width = w;
}

function toneFor(pct, goodHigh = true) {
  if (pct >= 20) return goodHigh ? "ok" : "";
  if (pct >= 10) return "warn";
  return "bad";
}

// ---------- sections ----------

const sections = {
  overview: "Overview",
  controls: "Controls",
  windows: "Open windows",
  settings: "Settings",
};

function showSection(name) {
  if (!sections[name]) name = "overview";
  for (const page of document.querySelectorAll(".page")) {
    page.classList.toggle("is-active", page.dataset.page === name);
  }
  for (const item of document.querySelectorAll(".nav-item")) {
    item.classList.toggle("is-active", item.dataset.goto === name);
  }
  setText(el.pageTitle, sections[name]);
  const content = document.querySelector(".content");
  if (content) content.scrollTop = 0;
}

for (const item of document.querySelectorAll(".nav-item")) {
  item.addEventListener("click", () => showSection(item.dataset.goto));
}

// ---------- render ----------

function render(s) {
  state = s;
  const setup = s.needs_setup;
  el.setup.hidden = !setup;
  el.dash.hidden = setup;
  setText(el.footVer, "v" + s.version);

  // top bar
  el.linkChip.className = "chip";
  if (s.needs_setup) {
    setText(el.linkText, "Not set up");
    el.linkChip.classList.add("is-warn");
  } else if (s.connected) {
    setText(el.linkText, "Connected" + (s.bot_name ? " · @" + s.bot_name : ""));
    el.linkChip.classList.add("is-ok");
  } else {
    setText(el.linkText, "Telegram unreachable");
    el.linkChip.classList.add("is-bad");
  }
  setText(el.hostChip, s.host || "");
  setText(el.verChip, "v" + s.version);
  const botURL = s.bot_name ? `https://t.me/${s.bot_name}` : "";
  for (const a of [el.tgLink, el.tgOpen]) {
    a.hidden = !botURL;
    if (botURL) a.href = botURL;
  }
  el.tgLink.hidden = !botURL || setup;

  if (setup) return;

  // page subtitle: one sentence about what this screen is looking at
  const where = s.host || "";
  const link = s.connected
    ? (s.bot_name ? `connected to @${s.bot_name}` : "connected")
    : (s.needs_setup ? "not set up yet" : "Telegram unreachable");
  setText(el.pageSub, [where, link].filter(Boolean).join(" · "));

  // pairing banner
  const pairing = !s.paired && s.pair_code;
  el.pairBanner.hidden = !pairing;
  if (pairing) {
    setText(el.pairCode, s.pair_code.split("").join(" "));
    if (Math.abs(pairLeft - s.pair_seconds) > 3) pairLeft = s.pair_seconds;
  }

  // machine
  const m = s.metrics || {};
  if (m.battery_pct >= 0) {
    setText(el.batPct, String(m.battery_pct));
    setText(el.batState, batteryState(m));
    setWidth(el.batBar, m.battery_pct);
    el.batBar.className = toneFor(m.battery_pct);
  } else {
    setText(el.batPct, "—");
    setText(el.batState, "No battery: plugged in, or a desktop");
    setWidth(el.batBar, 0);
    el.batBar.className = "";
  }
  setText(el.cpu, String(m.cpu_pct || 0));
  setWidth(el.cpuBar, m.cpu_pct || 0);
  el.cpuBar.className = m.cpu_pct > 85 ? "warn" : "";
  if (m.ram_total_gb > 0) {
    const usedPct = (100 * m.ram_used_gb) / m.ram_total_gb;
    setText(el.ram, `${m.ram_used_gb.toFixed(1)} of ${m.ram_total_gb.toFixed(0)} GB`);
    setWidth(el.ramBar, usedPct);
    el.ramBar.className = usedPct > 90 ? "warn" : "";
  } else {
    setText(el.ram, "—");
  }
  if (m.disk_total_gb > 0) {
    const freePct = (100 * m.disk_free_gb) / m.disk_total_gb;
    setText(el.disk, `${m.disk_free_gb.toFixed(0)} of ${m.disk_total_gb.toFixed(0)} GB free`);
    setWidth(el.diskBar, freePct);
    el.diskBar.className = freePct < 10 ? "warn" : "";
  } else {
    setText(el.disk, "—");
  }
  setText(el.uptime, `Windows up ${duration(m.uptime_sec || 0)} · Reachport running ${duration(s.app_uptime_sec || 0)}`);

  // telegram card
  setText(el.kvBot, s.bot_name ? "@" + s.bot_name : "—");
  setText(el.kvOwner, s.paired ? String(s.owner_id) : "not paired yet");
  setText(el.kvConn, s.connected ? (s.busy ? "Connected · working" : "Connected") : (s.link_error || "unreachable"));

  // brightness slider (only when known, and never while the person is dragging it)
  if (!el.bright.matches(":active")) {
    if (m.brightness >= 0) {
      el.bright.disabled = false;
      if (document.activeElement !== el.bright) el.bright.value = String(m.brightness);
      setText(el.brightOut, m.brightness + "%");
    } else {
      el.bright.disabled = true;
      setText(el.brightOut, "n/a");
    }
  }

  renderActivity(s.activity || []);
  renderSettings(s.settings || {});
}

function batteryState(m) {
  if (m.plugged_in && m.battery_pct >= 100) return "Fully charged";
  if (m.plugged_in) return m.battery_mins > 0
    ? `Charging · about ${duration(m.battery_mins * 60)} to full`
    : "Charging";
  if (m.battery_mins > 0) return `On battery · about ${duration(m.battery_mins * 60)} left`;
  return "On battery";
}

let lastActivity = "";
function renderActivity(events) {
  const key = JSON.stringify(events);
  if (key === lastActivity) return;
  lastActivity = key;
  el.activity.replaceChildren();
  if (!events.length) {
    const li = document.createElement("li");
    li.className = "empty";
    li.textContent = "Nothing yet.";
    el.activity.append(li);
    return;
  }
  for (const e of events.slice(0, 40)) {
    const li = document.createElement("li");
    const dot = document.createElement("span");
    dot.className = "dot " + (e.kind || "");
    const box = document.createElement("div");
    const time = document.createElement("time");
    time.textContent = clock(e.at);
    const text = document.createElement("div");
    text.textContent = e.text;
    box.append(time, text);
    li.append(dot, box);
    el.activity.append(li);
  }
}

function renderSettings(s) {
  if (settingsDirty) return;
  if (document.activeElement === el.closeTimeout) return;
  el.closeTimeout.value = String(s.close_timeout_seconds || 30);
  if (document.activeElement !== el.neverClose) {
    el.neverClose.value = (s.never_close || []).join(", ");
  }
  el.autostart.checked = !!s.autostart;
}

// ---------- apps ----------

let lastApps = "";
async function refreshApps() {
  if (!state || state.needs_setup) return;
  try {
    const { apps } = await api.apps();
    const key = JSON.stringify(apps);
    if (key === lastApps) return;
    lastApps = key;
    el.appsBody.replaceChildren();
    if (!apps.length) {
      const tr = document.createElement("tr");
      const td = document.createElement("td");
      td.colSpan = 3;
      td.className = "empty";
      td.textContent = "No open windows.";
      tr.append(td);
      el.appsBody.append(tr);
    } else {
      for (const a of apps) {
        const tr = document.createElement("tr");
        const name = document.createElement("td");
        name.textContent = a.name;
        const title = document.createElement("td");
        title.className = "window";
        title.textContent = a.title || "";
        title.title = a.title || "";
        const close = document.createElement("td");
        close.className = "right";
        const btn = document.createElement("button");
        btn.className = "close-btn";
        btn.type = "button";
        btn.textContent = "Close";
        btn.addEventListener("click", () => run("close:" + a.pid, a.name));
        close.append(btn);
        tr.append(name, title, close);
        el.appsBody.append(tr);
      }
    }
    setText(el.appsCount, apps.length === 1 ? "1 window" : `${apps.length} windows`);
  } catch (err) {
    setText(el.appsCount, "could not read");
  }
}

// ---------- actions ----------

async function run(action, label) {
  try {
    const res = await api.do(action);
    if (res.message) toast(res.message, res.kind || "ok");
    else if (label) toast(label, "ok");
    if (action === "screenshot") {
      el.shotTime.textContent = new Date().toLocaleTimeString();
      el.shotImg.src = await api.screenshot();
      el.shot.showModal();
    }
    refresh();
  } catch (err) {
    toast(err.message, "error");
  }
}

const POWER = {
  shutdown: {
    title: "Shut down the laptop?",
    body: () => `Every open app is asked to close first (${el.closeTimeout.value}s). Apps that ignore it, like one waiting on a "Save changes?" box, are force-closed after a short warning, and unsaved work in them is lost. You can cancel any time before it finishes.`,
    yes: "Shut down safely",
  },
  restart: {
    title: "Restart the laptop?",
    body: () => `Every open app is asked to close first (${el.closeTimeout.value}s), then Windows restarts. Apps that ignore the request are force-closed after a warning, and unsaved work in them is lost.`,
    yes: "Restart safely",
  },
};

document.querySelectorAll("[data-act]").forEach((btn) => {
  btn.addEventListener("click", () => {
    const action = btn.dataset.act;
    if (POWER[action]) {
      pendingPower = action;
      const p = POWER[action];
      el.confirmTitle.textContent = p.title;
      el.confirmBody.textContent = p.body();
      el.confirmYes.textContent = p.yes;
      el.confirm.showModal();
      return;
    }
    run(action);
  });
});

el.confirmNo.addEventListener("click", () => el.confirm.close());
el.confirm.addEventListener("close", () => { pendingPower = null; });
el.confirmYes.addEventListener("click", async () => {
  const action = pendingPower;
  el.confirm.close();
  if (!action) return;
  await run(action);
});

el.shotClose.addEventListener("click", () => el.shot.close());
el.shot.addEventListener("close", () => { el.shotImg.removeAttribute("src"); });

el.bright.addEventListener("change", () => run("bright:" + el.bright.value));
el.bright.addEventListener("input", () => setText(el.brightOut, el.bright.value + "%"));

el.openForm.addEventListener("submit", async (e) => {
  e.preventDefault();
  const name = el.openName.value.trim();
  if (!name) return;
  try {
    const res = await api.do("open", name);
    toast(res.message || "Opened " + name);
    el.openName.value = "";
    refreshApps();
  } catch (err) {
    toast(err.message, "error");
  }
});

el.settingsForm.addEventListener("submit", async (e) => {
  e.preventDefault();
  const body = {
    close_timeout_seconds: Number(el.closeTimeout.value) || 30,
    never_close: el.neverClose.value.split(",").map((s) => s.trim()).filter(Boolean),
    autostart: el.autostart.checked,
  };
  try {
    await api.settings(body);
    settingsDirty = false;
    toast("Settings saved");
    refresh();
  } catch (err) {
    toast(err.message, "error");
  }
});
for (const node of [el.closeTimeout, el.neverClose, el.autostart]) {
  node.addEventListener("input", () => { settingsDirty = true; });
}

el.tokenForm.addEventListener("submit", async (e) => {
  e.preventDefault();
  el.setupError.hidden = true;
  el.connect.disabled = true;
  el.connect.textContent = "Checking…";
  try {
    await api.token(el.token.value.trim());
    toast("Connected to Telegram");
    el.token.value = "";
    await refresh();
  } catch (err) {
    el.setupError.textContent = err.message;
    el.setupError.hidden = false;
  } finally {
    el.connect.disabled = false;
    el.connect.textContent = "Connect";
  }
});

// ---------- polling ----------

async function refresh() {
  try {
    const s = await api.state();
    render(s);
    if (!s.needs_setup) refreshApps();
  } catch (err) {
    el.linkChip.className = "chip is-bad";
    setText(el.linkText, "Program not answering");
  }
}

setInterval(refresh, 2000);
setInterval(refreshApps, 5000);
setInterval(() => {
  if (pairLeft > 0) {
    pairLeft = Math.max(0, pairLeft - 1);
    const m = Math.floor(pairLeft / 60);
    const s = pairLeft % 60;
    setText(el.pairLeft, `${m}:${String(s).padStart(2, "0")}`);
  }
}, 1000);

refresh();
refreshApps();
