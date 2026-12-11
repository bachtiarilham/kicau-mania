const fs = require("fs");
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
const t = (x) => Date.parse(x?.at);
const edge = read("edge.jsonl");
for (const phase of ["baseline", "after"]) {
  const a = read(phase + "/viewer.jsonl");
  for (const click of a.filter(
    (x) => x.event === "viewer_click" && x.label.startsWith("Fokus"),
  )) {
    const stop = a.find((x) => t(x) > t(click) && x.event === "viewer_click");
    const within = (x) => t(x) >= t(click) && (!stop || t(x) < t(stop));
    const v = a.filter(within);
    const e = edge.filter(within);
    const dt = (x) => (x ? t(x) - t(click) : null);
    const f = v.find((x) => x.event === "first_render" && x.width === 1920);
    const id = v.find(
      (x) =>
        x.event === "request" &&
        x.path.includes("web-focus") &&
        x.path.endsWith("/index.m3u8"),
    );
    const grid = v.filter((x) => x.event === "render" && x.width === 1280);
    const video = v.filter(
      (x) => x.event === "render" && x.width === 1920 && x.visible,
    );
    const errors = v.filter((x) => x.event === "error");
    console.log({
      phase,
      camera: click.label,
      at: click.at,
      encoder: dt(e.find((x) => x.event === "focus_start")),
      output: dt(
        e.find((x) => x.role === "focus" && x.event === "first_output"),
      ),
      manifestStart: dt(id),
      manifestReady: dt(
        v.find(
          (x) =>
            x.event === "response" && x.path === id?.path && x.status === 200,
        ),
      ),
      firstFhd: dt(f),
      visibleFhd: dt(video[0]),
      lastGridBeforeFhd: dt(grid.filter((x) => !f || t(x) < t(f)).at(-1)),
      gridManifestRequestsIncludingRedirects: v.filter(
        (x) =>
          x.event === "request" &&
          x.path.includes("web-grid") &&
          x.path.endsWith("index.m3u8"),
      ).length,
      errors: errors.map((x) => [x.width, dt(x), x.code]),
      gridMaxGap: Math.round(Math.max(...grid.map((x) => x.gap))),
    });
  }
}
