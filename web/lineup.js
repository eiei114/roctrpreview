// Which games are shown, and where yours sits among them. No DOM here, so it can be tested in Node.

// size counts every card in the row, yours included. A row without yours holds other games only.
export const ROWS = [
  { id: "ContinueRow", chart: "top-playing-now", size: 12, home: true, yours: true },
  { id: "RecGrid", chart: "up-and-coming", size: 8, home: true, yours: true, wide: true },
  { id: "PicksGrid", chart: "fun-with-friends", size: 8, home: true, yours: false, wide: true },
  { id: "TrendRow", chart: "top-trending", size: 15, yours: true },
  { id: "UpcomingRow", chart: "up-and-coming", size: 15, yours: true },
  { id: "TopPlayingRow", chart: "top-playing-now", size: 15, yours: true },
  { id: "FriendsRow", chart: "fun-with-friends", size: 15, yours: true },
  { id: "RevisitedRow", chart: "top-revisited", size: 15, yours: true }
];

export function shuffle(list, random = Math.random) {
  const out = [...list];
  for (let i = out.length - 1; i > 0; i--) {
    const j = Math.floor(random() * (i + 1));
    [out[i], out[j]] = [out[j], out[i]];
  }
  return out;
}

// Live order follows Roblox. Shuffled draws from the whole chart (about 95 games),
// and the home rows draw from all charts together without repeating a game.
export function buildRows(charts, shuffled, random = Math.random) {
  const unique = new Map(Object.values(charts).flat().map((game) => [game.universeId, game]));
  const homePool = shuffled ? shuffle([...unique.values()], random) : [];
  const rows = {};
  for (const row of ROWS) {
    const count = row.yours ? row.size - 1 : row.size;
    const chart = charts[row.chart] || [];
    if (!shuffled) rows[row.id] = chart.slice(0, count);
    else if (row.home) rows[row.id] = homePool.splice(0, count);
    else rows[row.id] = shuffle(chart, random).slice(0, count);
  }
  return rows;
}

export function newestIndex(games) {
  let best = -1;
  games.forEach((game, i) => {
    const time = Date.parse(game.created);
    if (!Number.isNaN(time) && (best < 0 || time > Date.parse(games[best].created))) best = i;
  });
  return best;
}

// roll is a number from 0 up to 1, kept per row so that redrawing does not move your card.
export function yourIndex(mode, games, roll) {
  if (mode === "first") return 0;
  if (mode === "newest") return Math.max(0, newestIndex(games));
  return Math.floor(roll * (games.length + 1));
}
