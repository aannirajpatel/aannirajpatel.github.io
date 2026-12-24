import { existsSync, statSync } from "node:fs";
import { execFileSync } from "node:child_process";
import path from "node:path";
import { pathToFileURL } from "node:url";

const root = process.cwd();
const src = path.join(root, "resume", "source.html");
const out = process.argv[2] ? path.resolve(root, process.argv[2]) : path.join(root, "res", "resume.pdf");

const candidates = [
  process.env.CHROME_PATH,
  "C:\\Program Files\\Google\\Chrome\\Application\\chrome.exe",
  "C:\\Program Files (x86)\\Microsoft\\Edge\\Application\\msedge.exe",
  "/usr/bin/google-chrome",
  "/usr/bin/chromium",
  "/usr/bin/chromium-browser",
  "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
].filter(Boolean);

const chrome = candidates.find((p) => existsSync(p));
if (!chrome) {
  console.error("Could not find Chrome/Edge/Chromium. Set CHROME_PATH and retry.");
  process.exit(1);
}

const fileUrl = pathToFileURL(src).href;
const args = [
  "--headless=new",
  "--disable-gpu",
  "--no-pdf-header-footer",
  "--print-to-pdf-no-header",
  "--virtual-time-budget=2000",
  `--print-to-pdf=${out}`,
  fileUrl,
];

execFileSync(chrome, args, { stdio: "inherit" });

const bytes = statSync(out).size;
console.log(`Generated ${path.relative(root, out)} (${bytes.toLocaleString()} bytes) via ${path.basename(chrome)}`);
