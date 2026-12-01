import { useEntropyStatus } from "../entropyStatus";

export function StatusPill({ desktop }: { desktop: boolean }) {
  const status = useEntropyStatus();
  if (!status) return <span>Connecting…</span>;

  const online = status.online;
  const host = status.source ? new URL(status.source).host : "";
  const detail = !desktop
    ? "Not running inside the desktop app"
    : online
      ? `Beacon from ${host} · ${status.ageSeconds}s ago · polled every ${status.pollSeconds}s`
      : status.lastError
        ? `drand unreachable, using OS entropy only: ${status.lastError}`
        : "Waiting for first drand beacon, using OS entropy only";

  return (
    <span
      title={detail}
      className={`inline-flex items-center gap-2 rounded-full border px-3 py-1 font-mono ${
        online ? "border-luck/30 bg-luck/5 text-luck" : "border-brass/30 bg-brass/5 text-brass"
      }`}
    >
      <span className="relative flex h-2 w-2">
        {online && <span className="absolute inline-flex h-full w-full animate-ping rounded-full bg-luck opacity-60" />}
        <span className={`relative inline-flex h-2 w-2 rounded-full ${online ? "bg-luck" : "bg-brass"}`} />
      </span>
      {status.label}
      {online && <span className="text-dust">· {status.ageSeconds}s</span>}
    </span>
  );
}
