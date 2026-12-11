const fs = require("node:fs");
function distribution(values) {
  const x = values.filter(Number.isFinite).sort((a, b) => a - b);
  const q = (p) => x[Math.ceil(p * x.length) - 1];
  return {
    n: x.length,
    p50: q(0.5),
    p95: q(0.95),
    p99: q(0.99),
    max: x.at(-1),
  };
}
for (const camera of ["117", "118"]) {
  const rows = fs
    .readFileSync("cam-" + camera + ".csv", "utf8")
    .trim()
    .split(/\r?\n/)
    .map((line) => line.split(","))
    .filter((x) => Number.isFinite(+x[1]));
  const pts = rows.map((x) => +x[1]);
  const keys = rows.filter((x) => x[4]?.includes("K")).map((x) => +x[1]);
  const intervals = (x) =>
    x.slice(1).map((n, i) => Math.round((n - x[i]) * 1000));
  console.log({
    camera,
    spanSeconds: pts.at(-1) - pts[0],
    ptsMs: distribution(intervals(pts)),
    nonIncreasing: intervals(pts).filter((n) => n <= 0).length,
    keyframeMs: distribution(intervals(keys)),
  });
}
