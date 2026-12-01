import { wasChanged, type HistoryEntry } from "../rolls";

const BADGE = "shrink-0 rounded border px-1.5 font-sans text-[10px] font-semibold tracking-wider uppercase";

export const DMBadge = () => <span className={`${BADGE} border-brass/50 text-brass`}>DM</span>;

export function RollBadges({ entry }: { entry: HistoryEntry }) {
  const hidden = entry.only === "dm" ? "DM only" : entry.only === "private" ? (entry.for ? "Blind" : "Private") : null;
  return (
    <>
      {entry.dm && <DMBadge />}
      {hidden && <span className={`${BADGE} border-fumble/50 bg-fumble/10 text-fumble`}>{hidden}</span>}
      {wasChanged(entry) && <span className={`${BADGE} border-brass/50 text-brass`}>Changed</span>}
      {entry.revealed && <span className={`${BADGE} border-luck/50 text-luck`}>Revealed</span>}
    </>
  );
}

interface RevealProps {
  entry: HistoryEntry;
  onReveal?: (e: HistoryEntry) => void;
}

export function RevealButton({ entry, onReveal }: RevealProps) {
  if (!entry.canReveal || !onReveal) return null;
  return (
    <button
      onClick={() => onReveal(entry)}
      className="rounded-md border border-edge px-2.5 py-1 text-xs text-dust hover:border-luck/60 hover:text-luck active:text-luck"
      title="Show this roll to everyone, marked as revealed"
    >
      Reveal to everyone
    </button>
  );
}
