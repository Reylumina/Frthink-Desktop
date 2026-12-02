import { spawnSync } from "node:child_process";
import { mkdirSync } from "node:fs";

const EDGE = "C:/Program Files (x86)/Microsoft/Edge/Application/msedge.exe";
const ROOT = "C:/Projects/Frthink-Desktop/design-demos";
const OUT = `${ROOT}/shots`;
mkdirSync(OUT, { recursive: true });

const jobs = [];
for (const [file, tag] of [["静纸", "jz"], ["制图台", "zt"], ["页边", "yb"]]) {
  for (const view of (file === "静纸" ? [["write","w"],["read","r"],["world","o"]] : [["w","w"],["r","r"],["o","o"]])) {
    jobs.push({ file, tag, hash: view[0], name: `${tag}-${view[0]}` });
  }
}

for (const job of jobs) {
  const url = `file:///${ROOT}/${encodeURIComponent(job.file)}.html#${job.hash}`;
  const out = `${OUT}/${job.name}.png`;
  const r = spawnSync(EDGE, [
    "--headless=new", "--disable-gpu", "--no-first-run", "--hide-scrollbars",
    `--user-data-dir=${ROOT}/.edgeprofile/${job.name}`,
    "--virtual-time-budget=3000", "--window-size=1440,900",
    `--screenshot=${out}`, url,
  ], { encoding: "utf8" });
  console.log(job.name, r.status, url);
}
