import assert from "node:assert/strict";
import test from "node:test";
import { ROWS, buildRows, newestIndex, shuffle, yourIndex } from "./lineup.js";

const chart = (from) => Array.from({ length: 95 }, (_, i) => ({ universeId: from + i, created: "2024-01-01T00:00:00Z" }));
const charts = Object.fromEntries([...new Set(ROWS.map((row) => row.chart))].map((name, i) => [name, chart(i * 50)]));
const ids = (games) => games.map((game) => game.universeId);

test("live order keeps Roblox's order", () => {
  const rows = buildRows(charts, false);
  assert.deepEqual(ids(rows.TrendRow), ids(charts["top-trending"].slice(0, 14)));
  assert.equal(rows.PicksGrid.length, 8);
});

test("shuffling reaches past the top of the chart and never repeats a game on Home", () => {
  const rows = buildRows(charts, true);
  const home = ROWS.filter((row) => row.home).flatMap((row) => ids(rows[row.id]));
  assert.equal(home.length, 11 + 7 + 8);
  assert.equal(new Set(home).size, home.length);

  const top = new Set(ids(charts["top-trending"].slice(0, 14)));
  const seen = new Set();
  for (let i = 0; i < 50; i++) ids(buildRows(charts, true).TrendRow).forEach((id) => seen.add(id));
  assert.ok([...seen].some((id) => !top.has(id)));
  assert.ok([...seen].every((id) => ids(charts["top-trending"]).includes(id)));
});

test("shuffle keeps every item and leaves the input alone", () => {
  const input = [1, 2, 3, 4, 5];
  assert.deepEqual(shuffle(input).sort(), input);
  assert.deepEqual(input, [1, 2, 3, 4, 5]);
});

test("the newest slot is the most recently released game", () => {
  const games = [{ created: "2020-01-01T00:00:00Z" }, { created: "" }, { created: "2026-12-14T21:07:46.163Z" }, { created: "2025-05-05T00:00:00Z" }];
  assert.equal(newestIndex(games), 2);
  assert.equal(yourIndex("newest", games, 0), 2);
  assert.equal(yourIndex("newest", [{ created: "" }], 0), 0);
});

test("random positions cover both ends of the row", () => {
  const games = charts["top-trending"].slice(0, 14);
  assert.equal(yourIndex("random", games, 0), 0);
  assert.equal(yourIndex("random", games, 0.999), 14);
  assert.equal(yourIndex("first", games, 0.999), 0);
});
