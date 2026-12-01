import { readFileSync } from "node:fs";
import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";
import tailwindcss from "@tailwindcss/vite";
import wails from "@wailsio/runtime/plugins/vite";

const version = readFileSync(new URL("../build/config.yml", import.meta.url), "utf8").match(/^  version: "(.+)"/m)?.[1];
if (!version) throw new Error("build/config.yml has no version");

export default defineConfig({
  define: { __VERSION__: JSON.stringify(version) },
  plugins: [react(), tailwindcss(), wails("./bindings")],
  build: { target: "es2020", outDir: "dist", emptyOutDir: true },
  server: { host: "127.0.0.1", port: Number(process.env.WAILS_VITE_PORT) || 9245, strictPort: true },
});
