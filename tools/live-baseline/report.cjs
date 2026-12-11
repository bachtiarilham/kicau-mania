const fs = require("node:fs");
const read = (file) =>
  fs
    .readFileSync(file, "utf8")
    .trim()
    .split(/\r?\n/)
    .flatMap((line) => {
      try {
        return [JSON.parse(line)];
      } catch {
        return [];
      }
    });
const event = (rows, name) => rows.filter((x) => x.event === name);
const time = (x) => Date.parse(x.at);
function stats(values) {
  const v = values.filter(Number.isFinite).sort((a, b) => a - b);
  const at = (q) => v[Math.ceil(q * v.length) - 1];
  return {
    n: v.length,
    p50: at(0.5),
    p95: at(0.95),
    p99: at(0.99),
    max: v.at(-1),
  };
}
const all = read("edge.jsonl");
const grid = event(all, "grid_create").at(-1);
if (!grid) {
  console.log("Waiting for grid", all.at(-1)?.at);
  process.exit();
}
const edge = all.filter((x) => x.run === grid.run);
const end = time(event(edge, "grid_destroy").at(-1) || edge.at(-1));
const viewer = read("baseline/viewer.jsonl").filter(
  (x) => time(x) >= time(grid) && time(x) <= end + 10000,
);
const resources = read("baseline/resources.jsonl").filter(
  (x) => time(x) >= time(grid) && time(x) <= end,
);
const writes = event(edge, "grid_write");
const rendered = event(viewer, "render").filter((x) => x.width === 1280);
const signals = [
  "grid_create",
  "grid_destroy",
  "input_start",
  "input_exit",
  "encoder_start",
  "encoder_stop",
  "first_output",
  "focus_start",
  "focus_stop",
  "viewer_click",
  "first_keyframe_segment",
  "first_render",
  "unmount",
  "waiting",
  "error",
  "request_failed",
  "click_unavailable",
];
const timeline = [...edge, ...viewer]
  .filter((x) => signals.includes(x.event))
  .sort((a, b) => time(a) - time(b))
  .map((x) => [
    x.at,
    x.event,
    x.role || x.label || x.dir || x.path || x.width,
    x.data?.camera_slot ?? x.slot,
  ]);
const report = {
  run: grid.run,
  seconds: (end - time(grid)) / 1000,
  traceLost: edge.at(-1).lost,
  gridFps:
    ((writes.length - 1) * 1000) /
    (time(writes.at(-1) || grid) - time(writes[0] || grid)),
  writeMs: stats(writes.map((x) => x.data.write_us / 1000)),
  writeGapMs: stats(writes.slice(1).map((x, i) => time(x) - time(writes[i]))),
  tiles: [0, 1].map((i) => ({
    slot: i,
    frames: event(edge, "tile_frame").filter((x) => x.data.camera_slot === i)
      .length,
    fallback: event(edge, "tile_draw").filter(
      (x) => x.data.camera_slot === i && x.data.fallback,
    ).length,
  })),
  gridRenderGapMs: stats(rendered.map((x) => x.gap)),
  gridDecodedDrops: event(viewer, "quality")
    .filter((x) => x.width === 1280)
    .at(-1)?.dropped,
  controlMs: stats(event(edge, "poll_response").map((x) => x.data.us / 1000)),
  cpu: stats(resources.map((x) => x.cpu)),
  gpu: stats(resources.map((x) => parseFloat(x.gpu))),
  timeline,
};
console.log(JSON.stringify(report, null, 2));
