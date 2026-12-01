import { useSyncExternalStore } from "react";
import { Roller, type EntropyStatus } from "./api";

// Not in App, or the whole UI would re-render every second.
const POLL_MS = 1000;

let status: EntropyStatus | null = null;
let timer: ReturnType<typeof setInterval> | undefined;
const listeners = new Set<() => void>();

function refresh() {
  Roller.GetEntropyStatus()
    .then((s) => {
      status = s;
      listeners.forEach((notify) => notify());
    })
    .catch(() => {});
}

function startOrStop() {
  const wanted = listeners.size > 0 && !document.hidden;
  if (wanted && timer === undefined) {
    refresh();
    timer = setInterval(refresh, POLL_MS);
  } else if (!wanted && timer !== undefined) {
    clearInterval(timer);
    timer = undefined;
  }
}

function subscribe(notify: () => void) {
  if (listeners.size === 0) document.addEventListener("visibilitychange", startOrStop);
  listeners.add(notify);
  startOrStop();
  return () => {
    listeners.delete(notify);
    if (listeners.size === 0) document.removeEventListener("visibilitychange", startOrStop);
    startOrStop();
  };
}

export const useEntropyStatus = () => useSyncExternalStore(subscribe, () => status);
