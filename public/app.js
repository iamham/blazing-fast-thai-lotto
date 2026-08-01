/* Thai lotto result page: fetches /api/latest and renders it.
   Auto-refreshes only while a fresh result is expected (draw-day window or a
   preliminary result on screen); otherwise a single load is enough. */

const REFRESH_MS = 60_000;
const baht = new Intl.NumberFormat("th-TH");

// Prize keys beyond the headline four, shown only when present (official results).
const EXTRA_KEYS = ["near1", "second", "third", "fourth", "fifth"];

let refreshTimer = null;
let lastResult = null;

function bangkokNow() {
  return new Date(new Date().toLocaleString("en-US", { timeZone: "Asia/Bangkok" }));
}

function inDrawWindow() {
  const now = bangkokNow();
  const day = now.getDate();
  const mins = now.getHours() * 60 + now.getMinutes();
  return (day === 1 || day === 16) && mins >= 13 * 60 && mins < 18 * 60;
}

function shouldAutoRefresh() {
  return inDrawWindow() || (lastResult && lastResult.status === "preliminary");
}

function setText(id, text) {
  document.getElementById(id).textContent = text;
}

function show(id, visible) {
  document.getElementById(id).hidden = !visible;
}

function renderBadge(result) {
  const badge = document.getElementById("status-badge");
  badge.classList.remove("badge--loading", "badge--official", "badge--preliminary");
  if (result.status === "official") {
    badge.classList.add("badge--official");
    badge.textContent = "ผลอย่างเป็นทางการ (กองสลาก)";
  } else {
    badge.classList.add("badge--preliminary");
    badge.textContent = "ผลเบื้องต้น (Sanook) — รอกองสลากยืนยัน";
  }
  if (result.stale) {
    badge.textContent += " · ข้อมูลค้าง";
  }
}

function renderPrizeInto(id, prize) {
  setText(id, prize.numbers.join("  "));
  setText(id + "-amount", `รางวัลละ ${baht.format(prize.amount)} บาท`);
}

function renderExtras(prizes) {
  const container = document.getElementById("extra-list");
  container.innerHTML = "";
  let any = false;
  for (const key of EXTRA_KEYS) {
    const prize = prizes[key];
    if (!prize) continue;
    any = true;
    const block = document.createElement("div");
    block.className = "extra";
    const title = document.createElement("h3");
    title.className = "extra__label";
    title.textContent = `${prize.label} · รางวัลละ ${baht.format(prize.amount)} บาท`;
    const numbers = document.createElement("p");
    numbers.className = "extra__numbers";
    numbers.textContent = prize.numbers.join(" ");
    block.append(title, numbers);
    container.append(block);
  }
  show("extra-prizes", any);
}

function render(result) {
  lastResult = result;
  setText("draw-date", result.drawDateThai);
  renderBadge(result);
  show("discrepancy-banner", Boolean(result.discrepancy));
  show("error-banner", false);

  if (result.prizes.first) {
    setText("first-number", result.prizes.first.numbers.join("  "));
    setText("first-amount", `รางวัลละ ${baht.format(result.prizes.first.amount)} บาท`);
    show("hero", true);
  }
  for (const key of ["front3", "back3", "last2"]) {
    if (result.prizes[key]) renderPrizeInto(key, result.prizes[key]);
  }
  show("minor-grid", true);
  renderExtras(result.prizes);

  const updated = new Date(result.fetchedAt).toLocaleTimeString("th-TH", {
    timeZone: "Asia/Bangkok", hour: "2-digit", minute: "2-digit",
  });
  const sourceName = result.source === "glo" ? "กองสลาก (GLO)" : "Sanook";
  setText("updated-at", `อัปเดตล่าสุด ${updated} น. · แหล่งข้อมูล: ${sourceName}`);
}

async function load() {
  try {
    const resp = await fetch("/api/latest");
    if (!resp.ok) throw new Error(`HTTP ${resp.status}`);
    render(await resp.json());
  } catch (err) {
    console.error("load failed:", err);
    // Keep the last rendered result on screen; just surface the banner.
    show("error-banner", true);
  }
  scheduleRefresh();
}

function scheduleRefresh() {
  clearTimeout(refreshTimer);
  if (shouldAutoRefresh()) {
    refreshTimer = setTimeout(load, REFRESH_MS);
  }
}

load();
