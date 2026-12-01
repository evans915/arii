import { readFileSync, writeFileSync } from "node:fs";

const full = process.argv[2] ?? "";
const version = full.split("-")[0];
if (!/^\d+\.\d+\.\d+$/.test(version)) {
  console.error(`usage: node scripts/set-version.mjs <major.minor.patch>  (got "${full}")`);
  process.exit(1);
}

const [major, minor, patch] = version.split(".").map(Number);
if (minor > 99 || patch > 99) {
  console.error(`minor and patch must be 99 or less, so phone build numbers keep going up (got "${full}")`);
  process.exit(1);
}
// 1.2.3 -> 10203. Android doesn't allow 0.
const buildNumber = Math.max(1, major * 10000 + minor * 100 + patch);

const stamp = (file, pattern, replacement) => {
  const path = new URL(`../${file}`, import.meta.url);
  const before = readFileSync(path, "utf8");
  if (before.search(pattern) < 0) throw new Error(`${file}: no version found to replace`);
  writeFileSync(path, before.replace(pattern, replacement));
};

const plistVersion = /(<key>CFBundle(?:ShortVersionString|Version)<\/key>\s*<string>)[^<]*/g;
stamp("build/darwin/Info.plist", plistVersion, `$1${version}`);
stamp("build/darwin/Info.dev.plist", plistVersion, `$1${version}`);
stamp("build/windows/info.json", /("(?:file_version|product_version|FileVersion|ProductVersion)": ")[^"]*/g, `$1${version}`);
stamp("build/windows/wails.exe.manifest", /(name="io\.github\.arii\.dice" version=")[^"]*/, `$1${version}.0`);
stamp("build/config.yml", /^(  version: ")[^"]*/m, `$1${version}`);
stamp("android/app/build.gradle", /(versionCode )\d+/, `$1${buildNumber}`);
stamp("android/app/build.gradle", /(versionName ")[^"]*/, `$1${version}`);
stamp("ios/App/App.xcodeproj/project.pbxproj", /(MARKETING_VERSION = )[^;]*/g, `$1${version}`);
stamp("ios/App/App.xcodeproj/project.pbxproj", /(CURRENT_PROJECT_VERSION = )[^;]*/g, `$1${buildNumber}`);
console.log(`version ${version} (phone build ${buildNumber})`);
