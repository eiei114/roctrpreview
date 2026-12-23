import { ROWS, buildRows, newestIndex, yourIndex } from "./lineup.js";

const DEFAULTS = { name: "My Awesome Game", like: "95%", players: "12.3K", icon: "template-icon.svg", thumb: "template-thumbnail.svg" };
const PIN_KEY = "roctrpreview.pinned";

const yours = { ...DEFAULTS };
let charts = null; // latest answer from /api/charts
let rows = null; // the games on screen, by row ID
let pinnedAt = null; // set while the games are pinned
let positionMode = "random";
let rolls = {};
let search = { query: "", games: [], loading: false };
let searchTimer = null;
let searchCount = 0;
let view = "home";

const el = (id) => document.getElementById(id);
const all = (selector, root = document) => [...root.querySelectorAll(selector)];

/* ───────── Cards ───────── */
const ICONS = {
  like: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M7 10.5V20H4.2a1.2 1.2 0 0 1-1.2-1.2v-7.1A1.2 1.2 0 0 1 4.2 10.5H7Zm0 0 4.1-7.2a1.4 1.4 0 0 1 2.6.9L13 8.2h5.1a2 2 0 0 1 2 2.4l-1.3 7.2a2 2 0 0 1-2 1.6H7"></path></svg>',
  players: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="9" cy="8" r="3"></circle><path d="M3 20c0-3.3 2.7-6 6-6s6 2.7 6 6"></path><path d="M16 5.3a3 3 0 0 1 0 5.4M17.5 14.3c2 .7 3.5 2.6 3.5 4.7"></path></svg>'
};

function make(tag, className, text) {
  const node = document.createElement(tag);
  if (className) node.className = className;
  if (text != null) node.textContent = text;
  return node;
}

function shortCount(n) {
  if (n >= 1e6) return (n / 1e6).toFixed(1).replace(/\.0$/, "") + "M";
  if (n >= 1e3) return (n / 1e3).toFixed(1).replace(/\.0$/, "") + "K";
  return String(n || 0);
}

function likePercent(game) {
  const votes = game.totalUpVotes + game.totalDownVotes;
  return votes > 0 ? Math.round((game.totalUpVotes / votes) * 100) + "%" : "--";
}

function card(game, wide) {
  const prefix = wide ? "WideTile" : "GameTile";
  const info = game
    ? { name: game.name, like: likePercent(game), players: shortCount(game.playerCount), image: wide ? game.thumb : game.icon }
    : { ...yours, image: wide ? yours.thumb : yours.icon };

  const tile = make("div", prefix + (game ? "" : " IsYours"));
  const picture = make("div", prefix + "Thumb");
  if (info.image) {
    const img = make("img");
    img.src = info.image;
    img.alt = "";
    img.loading = "lazy";
    img.draggable = false;
    img.addEventListener("error", () => img.remove());
    picture.append(img);
  }
  if (!game) picture.append(make("span", "YourBadge", "Yours"));

  const name = make("div", prefix + "Name", info.name);
  name.title = info.name;
  const meta = make("div", prefix + "Meta");
  for (const [icon, value] of [["like", info.like], ["players", info.players]]) {
    const item = make("span", "MetaItem");
    item.innerHTML = ICONS[icon];
    item.append(make("span", "", value));
    meta.append(item);
  }
  tile.append(picture, name, meta);
  return tile;
}

function skeleton(wide) {
  const prefix = wide ? "WideTile" : "GameTile";
  const tile = make("div", prefix);
  tile.append(make("div", prefix + "Thumb Shimmer"), make("div", "SkeletonLine Shimmer"), make("div", "SkeletonLine Short Shimmer"));
  return tile;
}

function cardsWithYours(games, rowId, wide) {
  rolls[rowId] ??= Math.random();
  const cards = games.map((game) => card(game, wide));
  cards.splice(yourIndex(positionMode, games, rolls[rowId]), 0, card(null, wide));
  return cards;
}

/* ───────── Drawing ───────── */
function render() {
  for (const row of ROWS) {
    const games = rows && rows[row.id];
    let cards;
    if (!games) cards = Array.from({ length: 8 }, () => skeleton(row.wide));
    else if (row.yours) cards = cardsWithYours(games, row.id, row.wide);
    else cards = games.map((game) => card(game, row.wide));
    el(row.id).replaceChildren(...cards);
  }

  el("SearchTitle").textContent = 'Results for "' + search.query + '"';
  if (search.loading) {
    el("SearchGrid").replaceChildren(...Array.from({ length: 12 }, () => skeleton(false)));
  } else {
    el("SearchGrid").replaceChildren(...cardsWithYours(search.games.slice(0, 23), "SearchGrid", false));
  }

  const pinned = pinnedAt !== null;
  setSwitch("PinToggle", pinned);
  el("ShuffleGamesBtn").disabled = pinned || !charts;
  el("LatestBtn").disabled = pinned;
  el("PinNote").textContent = pinned
    ? "Pinned " + new Date(pinnedAt).toLocaleString() + ". The same games come back every time you open the preview."
    : "Pin the games to compare thumbnails under the same conditions.";
  el("ShufflePositionBtn").disabled = positionMode !== "random";
  el("PositionNote").textContent = positionNote();
  requestAnimationFrame(updateArrows);
}

function positionNote() {
  if (positionMode === "first") return "First card of every row.";
  if (positionMode === "random") return "A random place in every row.";
  const games = rows ? rows[view === "charts" ? "TrendRow" : "RecGrid"] : [];
  const newest = games[newestIndex(games)];
  if (!newest) return "Where the most recently released game of each row sits.";
  return "Where the most recently released game of each row sits. Now next to " + newest.name + " (" + newest.created.slice(0, 10) + ").";
}

function setStatus(text) {
  el("StatusText").textContent = text;
}

function setSwitch(id, on) {
  el(id).classList.toggle("On", on);
  el(id).setAttribute("aria-checked", String(on));
}

/* ───────── Games ───────── */
async function getJSON(url) {
  const res = await fetch(url);
  const body = await res.json();
  if (!res.ok) throw new Error(body.error || "HTTP " + res.status);
  return body;
}

async function loadCharts(fresh) {
  el("LoadingBar").classList.add("Visible");
  el("LatestBtn").disabled = true;
  setStatus("Loading games from Roblox…");
  try {
    const body = await getJSON("/api/charts" + (fresh ? "?fresh=1" : ""));
    charts = body.charts;
    if (pinnedAt === null) rows = buildRows(charts, false);
    const time = new Date(body.fetchedAt).toLocaleTimeString();
    setStatus(body.failed.length ? "Roblox did not answer for: " + body.failed.join(", ") + ". Showing what was saved." : "Games as of " + time);
  } catch (error) {
    setStatus("Could not load games: " + error.message);
  }
  el("LoadingBar").classList.remove("Visible");
  render();
}

function restorePin() {
  try {
    const saved = JSON.parse(localStorage.getItem(PIN_KEY));
    if (saved && ROWS.every((row) => Array.isArray(saved.rows[row.id]))) {
      rows = saved.rows;
      pinnedAt = saved.at;
    }
  } catch {
    localStorage.removeItem(PIN_KEY);
  }
}

function togglePin() {
  if (pinnedAt !== null) {
    pinnedAt = null;
    localStorage.removeItem(PIN_KEY);
  } else if (rows) {
    const at = Date.now();
    try {
      localStorage.setItem(PIN_KEY, JSON.stringify({ at, rows }));
      pinnedAt = at;
    } catch (error) {
      setStatus("Could not pin the games: " + error.message);
    }
  }
  render();
}

/* ───────── Search ───────── */
async function runSearch(query) {
  const current = ++searchCount;
  search = { query, games: [], loading: true };
  switchView("search");
  try {
    const { games } = await getJSON("/api/search?q=" + encodeURIComponent(query));
    if (current !== searchCount) return;
    search = { query, games, loading: false };
    setStatus(games.length + " search results");
  } catch (error) {
    if (current !== searchCount) return;
    search = { query, games: [], loading: false };
    setStatus("Search failed: " + error.message);
  }
  render();
}

function queueSearch(delay) {
  clearTimeout(searchTimer);
  searchTimer = setTimeout(() => {
    const query = el("SearchInput").value.trim();
    if (query && query !== search.query) runSearch(query);
    else if (query) switchView("search");
    else if (view === "search") switchView("home");
  }, delay);
}

/* ───────── Page ───────── */
function switchView(next) {
  view = next;
  for (const page of all(".PageView")) page.classList.toggle("Show", page.id === view + "Page");
  for (const link of all(".TopNavItem[data-view], .SideNavItem[data-view]")) link.classList.toggle("Active", link.dataset.view === view);
  window.scrollTo(0, 0);
  render();
}

function updateArrows() {
  for (const wrap of all(".CarouselWrap")) {
    const row = wrap.querySelector(".Carousel");
    wrap.querySelector(".ArrowPrev").classList.toggle("Visible", row.scrollLeft > 2);
    wrap.querySelector(".ArrowNext").classList.toggle("Visible", row.scrollLeft < row.scrollWidth - row.clientWidth - 2);
  }
}

function setDrawer(open) {
  document.body.classList.toggle("DrawerOpen", open);
  el("Drawer").setAttribute("aria-hidden", String(!open));
  el("PreviewBtn").setAttribute("aria-expanded", String(open));
}

function setTheme(dark) {
  document.documentElement.dataset.theme = dark ? "dark" : "light";
  setSwitch("ThemeToggle", dark);
}

function syncInputs() {
  el("GameName").value = yours.name;
  el("GameLike").value = yours.like;
  el("GamePlayers").value = yours.players;
}

function setUpload(prefix, url) {
  el(prefix + "Preview").hidden = !url;
  el(prefix + "Zone").classList.toggle("HasImg", !!url);
  if (url) el(prefix + "Preview").querySelector("img").src = url;
  else el(prefix + "Input").value = "";
}

function onUpload(prefix, key) {
  el(prefix + "Input").addEventListener("change", (event) => {
    const file = event.target.files[0];
    if (!file) return;
    if (yours[key].startsWith("blob:")) URL.revokeObjectURL(yours[key]);
    yours[key] = URL.createObjectURL(file);
    setUpload(prefix, yours[key]);
    render();
  });
}

for (const link of all("[data-view]")) {
  link.addEventListener("click", (event) => {
    event.preventDefault();
    switchView(link.dataset.view);
  });
}
for (const link of all("[data-noop]")) link.addEventListener("click", (event) => event.preventDefault());
for (const wrap of all(".CarouselWrap")) {
  const row = wrap.querySelector(".Carousel");
  const step = (direction) => row.scrollBy({ left: direction * row.clientWidth * 0.85, behavior: "smooth" });
  wrap.querySelector(".ArrowPrev").addEventListener("click", () => step(-1));
  wrap.querySelector(".ArrowNext").addEventListener("click", () => step(1));
  row.addEventListener("scroll", updateArrows, { passive: true });
}
window.addEventListener("resize", updateArrows);

el("SearchInput").addEventListener("input", () => queueSearch(450));
el("SearchInput").addEventListener("keydown", (event) => {
  if (event.key === "Enter") queueSearch(0);
});

el("PreviewBtn").addEventListener("click", () => setDrawer(!document.body.classList.contains("DrawerOpen")));
el("DrawerClose").addEventListener("click", () => setDrawer(false));
el("DrawerBackdrop").addEventListener("click", () => setDrawer(false));
document.addEventListener("keydown", (event) => {
  if (event.key === "Escape") setDrawer(false);
});

for (const [id, key, empty] of [["GameName", "name", "Your Game"], ["GameLike", "like", "0%"], ["GamePlayers", "players", "0"]]) {
  el(id).addEventListener("input", () => {
    yours[key] = el(id).value || empty;
    render();
  });
}
onUpload("Icon", "icon");
onUpload("Thumb", "thumb");

el("ShuffleGamesBtn").addEventListener("click", () => {
  rows = buildRows(charts, true);
  render();
});
el("LatestBtn").addEventListener("click", () => loadCharts(true));
el("PinToggle").addEventListener("click", togglePin);
el("PositionMode").addEventListener("change", () => {
  positionMode = el("PositionMode").value;
  render();
});
el("ShufflePositionBtn").addEventListener("click", () => {
  rolls = {};
  render();
});
el("HlToggle").addEventListener("click", () => {
  setSwitch("HlToggle", !document.body.classList.toggle("HideHL"));
});
el("ThemeToggle").addEventListener("click", () => setTheme(document.documentElement.dataset.theme !== "dark"));
el("ResetBtn").addEventListener("click", () => {
  Object.assign(yours, DEFAULTS);
  syncInputs();
  setUpload("Icon", null);
  setUpload("Thumb", null);
  render();
});

setTheme(window.matchMedia("(prefers-color-scheme: dark)").matches);
el("PositionMode").value = positionMode;
syncInputs();
restorePin();
render();
loadCharts(false);
