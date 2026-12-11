const fs = require("node:fs");
const read = (file) =>
  fs
    .readFileSync(file, "utf8")
    .trim()
    .split(/\r?\n/)
    .flatMap((s) => {
      try {
        return [JSON.parse(s)];
      } catch {
        return [];
      }
    });
const t = (x) => Date.parse(x.at);
const rows = read("edge.jsonl");
const run = rows.filter((x) => x.event === "grid_create").at(-1).run;
const e = rows.filter((x) => x.run === run);
const group = (name) => e.filter((x) => x.event === name);
const grid = group("grid_write");
const start = t(grid[0]),
  end = t(grid.at(-1));
const resources = ["baseline", "after"]
  .flatMap((f) => read(f + "/resources.jsonl"))
  .filter((x) => t(x) >= start && t(x) <= end);
function stats(v) {
  const a = v.filter(Number.isFinite).sort((a, b) => a - b);
  const q = (p) => a[Math.ceil(a.length * p) - 1];
  return {
    n: a.length,
    p50: q(0.5),
    p95: q(0.95),
    p99: q(0.99),
    max: a.at(-1),
  };
}
const gaps = (a) => stats(a.slice(1).map((x, i) => t(x) - t(a[i])));
const eventCounts = Object.fromEntries(
  [...new Set(e.map((x) => x.event))].map((k) => [k, group(k).length]),
);
const trials = group("focus_start").map((x) => {
  const samples = e.filter(
    (y) => y.pipeline === x.pipeline && y.event === "encoder_progress",
  );
  const last = Object.assign({}, ...samples.map((x) => x.data));
  const early = samples.filter((y) => t(y) - t(x) < 20000);
  const r = resources.filter((y) => t(y) > t(x) && t(y) - t(x) < 20000);
  const tx = (z) => z.network.reduce((s, n) => s + n.tx, 0);
  return {
    slot: x.slot,
    start: x.at,
    first20sFps: stats(early.map((y) => y.data.fps)),
    cpu: stats(r.map((x) => x.cpu)),
    networkMbps: stats(
      r
        .slice(1)
        .map(
          (y, i) =>
            Math.round(((0.008 * (tx(y) - tx(r[i]))) / (t(y) - t(r[i]))) * 10) /
            10,
        ),
    ),
    last,
  };
});
const tiles = [0, 1].map((i) => {
  const f = group("tile_frame").filter((x) => x.data.camera_slot === i);
  const d = group("tile_draw").filter(
    (x) => x.data.camera_slot === i && x.data.fallback,
  );
  return {
    slot: i,
    frames: f.length,
    gap: gaps(f),
    first: f[0]?.at,
    initialFallback: d.filter((x) => t(x) <= t(f[0])).length,
    laterFallback: d.filter((x) => t(x) > t(f[0])).length,
  };
});
const viewers = ["baseline", "after"].map((phase) => {
  const a = read(phase + "/viewer.jsonl").filter(
    (x) => t(x) >= start && t(x) <= end,
  );
  const frames = a.filter((x) => x.event === "render" && x.width === 1280);
  return {
    phase,
    gridFrames: frames.length,
    renderGap: stats(frames.map((x) => x.gap)),
    darkOrFlat: [0, 1].map(
      (i) =>
        frames.filter(
          (x) => x.stats[i] && (x.stats[i][0] < 15 || x.stats[i][1] < 3),
        ).length,
    ),
    poll: stats(
      a
        .filter(
          (x) =>
            x.event === "response" &&
            x.path === "/api/v1/media/livestream-programs",
        )
        .map((x) => x.ms),
    ),
  };
});
console.log(
  JSON.stringify(
    {
      run,
      start: grid[0].at,
      end: grid.at(-1).at,
      seconds: (end - start) / 1000,
      fps: (1000 * (grid.length - 1)) / (end - start),
      gap: gaps(grid),
      steadyGap: gaps(grid.filter((x) => t(x) > start + 2000)),
      gridEncoder: Object.assign(
        {},
        ...e
          .filter((x) => x.role === "grid" && x.event === "encoder_progress")
          .map((x) => x.data),
      ),
      eventCounts,
      traceLost: e.at(-1).lost,
      tiles,
      trials,
      viewers,
      cpu: stats(resources.map((x) => x.cpu)),
      gpu: stats(resources.map((x) => parseFloat(x.gpu))),
    },
    null,
    2,
  ),
);
