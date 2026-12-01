// Writes the licenses of everything in the apps to frontend/public/licenses.txt.
import { execFileSync } from "node:child_process";
import { mkdirSync, readdirSync, readFileSync, writeFileSync } from "node:fs";
import { dirname, join, relative, sep } from "node:path";
import { fileURLToPath } from "node:url";

const root = fileURLToPath(new URL("..", import.meta.url));
const frontend = join(root, "frontend");
const npm = (name) => join(frontend, "node_modules", name);
const read = (path) => readFileSync(path, "utf8").replaceAll("\r\n", "\n").trim();

const licenseFiles = (dir) =>
  readdirSync(dir)
    .filter((f) => /^(licen[sc]e|copying|notice|patents)(\.|$)/i.test(f))
    .sort();

function licenseIn(dir) {
  const files = licenseFiles(dir);
  if (!files.length) throw new Error(`${dir} has no license file`);
  return files.map((f) => read(join(dir, f))).join("\n\n");
}

const go = (args, env) => execFileSync("go", args, { cwd: root, encoding: "utf8", env: { ...process.env, CGO_ENABLED: "1", ...env } });

// Some modules include code with its own license, so check the folders too.
const modules = new Map();
const nested = new Map();
const targets = [
  ...["windows", "darwin", "linux"].map((os) => [os, "-tags=production", "."]),
  ...["android", "ios"].map((os) => [os, "./mobile", "golang.org/x/mobile/bind"]),
];
for (const [GOOS, ...packages] of targets) {
  const list = go(["list", "-deps", "-f", "{{with .Module}}{{if not .Main}}{{.Path}}\t{{.Dir}}\t{{$.Dir}}{{end}}{{end}}", ...packages], { GOOS, GOARCH: "arm64" });
  for (const line of list.split("\n").filter(Boolean)) {
    const [path, dir, packageDir] = line.trim().split("\t");
    modules.set(path, dir);
    for (let d = packageDir; d !== dir; d = dirname(d)) {
      if (licenseFiles(d).length) nested.set([path, ...relative(dir, d).split(sep)].join("/"), d);
    }
  }
}

// Leaves out vite's licenses for its own build tools.
const vite = read(join(npm("vite"), "LICENSE.md")).split("# Licenses of bundled dependencies")[0].trim();
// The npm package has no license file, but it comes from the Wails repo.
const wails = licenseIn(modules.get("github.com/wailsapp/wails/v3"));
const apache = read(join(npm("typescript"), "LICENSE.txt"));

const sections = [
  ["arii", read(join(root, "LICENSE"))],
  [
    "System Reference Document 5.2.1",
    `This work includes material from the System Reference Document 5.2.1 ("SRD 5.2.1") by Wizards of the Coast LLC, available at https://www.dndbeyond.com/srd. The SRD 5.2.1 is licensed under the Creative Commons Attribution 4.0 International License, available at https://creativecommons.org/licenses/by/4.0/legalcode.`,
  ],
  ["Go", licenseIn(go(["env", "GOROOT"]).trim())],
  ...[...modules, ...nested].sort(([a], [b]) => (a < b ? -1 : 1)).map(([path, dir]) => [path, licenseIn(dir)]),
  ["@wailsio/runtime", wails],
  ...["react", "react-dom", "scheduler", "tailwindcss", "@capacitor/core", "@capacitor/android", "@capacitor/ios"].map((p) => [p, licenseIn(npm(p))]),
  ["vite", vite],
  ["Android and iOS apps: Apache Cordova. Android app: AndroidX, Kotlin, kotlinx.coroutines, Guava ListenableFuture and JSpecify", apache],
];

const line = "=".repeat(30);
mkdirSync(join(frontend, "public"), { recursive: true });
writeFileSync(join(frontend, "public", "licenses.txt"), sections.map(([name, text]) => `${line}\n${name}\n${line}\n\n${text}\n`).join("\n"));
console.log(`${sections.length} licenses`);
