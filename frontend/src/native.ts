import { Capacitor, registerPlugin } from "@capacitor/core";
import type { MouseEvent } from "react";
import { Browser, objectNames, setTransport, type RuntimeTransport } from "@wailsio/runtime";
import { previewTransport } from "./preview";

interface AriiPlugin {
  call(opts: { method: string; args: string }): Promise<{ result: string }>;
  copyText(opts: { text: string }): Promise<void>;
  haptic(): Promise<void>;
  addListener(event: "event", cb: (ev: { name: string; data: string }) => void): Promise<unknown>;
}

export const isMobileApp = (): boolean => Capacitor.isNativePlatform();

function isWailsWindow(): boolean {
  const w = window as any;
  return Boolean(w.chrome?.webview?.postMessage || w.webkit?.messageHandlers?.external?.postMessage);
}

export const hasBackend = (): boolean => isMobileApp() || isWailsWindow();

let arii: AriiPlugin | undefined;

export function haptic(): void {
  void arii?.haptic().catch(() => {});
}

// Phones and web browsers can open the link themselves.
export function openLink(e: MouseEvent, url: string): void {
  if (!isWailsWindow() || isMobileApp()) return;
  e.preventDefault();
  void Browser.OpenURL(url).catch(() => {});
}

export function connectBackend(): void {
  if (isMobileApp()) connectPhone();
  else if (!isWailsWindow()) setTransport(previewTransport);
}

// From clipboard.ts in @wailsio/runtime.
const CLIPBOARD_SET_TEXT = 0;

function connectPhone(): void {
  const plugin = (arii = registerPlugin<AriiPlugin>("Arii"));

  const transport: RuntimeTransport = {
    async call(object, method, _window, args) {
      if (object === objectNames.Call) {
        const { result } = await plugin.call({ method: args.methodName, args: JSON.stringify(args.args) });
        return result ? JSON.parse(result) : undefined;
      }
      if (object === objectNames.Clipboard && method === CLIPBOARD_SET_TEXT) {
        return plugin.copyText({ text: args.text });
      }
      throw new Error("Not supported in the phone app");
    },
  };
  setTransport(transport);

  void plugin.addListener("event", ({ name, data }) => {
    // Internal Wails API, check this when upgrading.
    (window as any)._wails.dispatchWailsEvent({ name, data: data ? JSON.parse(data) : null });
  });

  // Wails' default also blocks long-press on phones.
  document.documentElement.style.setProperty("--default-contextmenu", "show");
}
