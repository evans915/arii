import { memo } from "react";
import { dieValues, isAdded, rollerName, type HistoryEntry } from "../rolls";
import { RevealButton, RollBadges } from "./RollBadges";
import { faceTone } from "./ResultStage";

const CHIP: Record<string, string> = {
  crit: "border-crit/50 text-crit",
  fumble: "border-fumble/50 text-fumble",
  plain: "border-edge text-chalk/80",
};

interface Props {
  entries: HistoryEntry[];
  selectedId?: number;
  onSelect: (e: HistoryEntry) => void;
  onClear: () => void;
  onReveal?: (e: HistoryEntry) => void;
  hiddenOnPhone?: boolean;
}

export const HistoryPanel = memo(function HistoryPanel({ entries, selectedId, onSelect, onClear, onReveal, hiddenOnPhone }: Props) {
  return (
    <aside
      className={`${hiddenOnPhone ? "hidden" : "flex"} min-h-0 w-full flex-1 flex-col bg-panel/60 md:flex`}
    >
      <div className="flex items-center justify-between px-4 py-3">
        <h2 className="text-xs font-semibold tracking-widest text-dust uppercase">Roll History</h2>
        {entries.length > 0 && (
          <button onClick={onClear} className="text-xs text-dust hover:text-chalk">
            Clear
          </button>
        )}
      </div>
      <ol className="min-h-0 flex-1 space-y-2 overflow-y-auto px-3 pb-3">
        {entries.length === 0 && <li className="px-1 text-sm text-dust/70">No rolls yet.</li>}
        {entries.map((e) => (
          <li key={e.id}>
            <button
              onClick={() => onSelect(e)}
              className={`w-full rounded-lg border p-3 text-left transition ${
                e.id === selectedId ? "border-brass/50 bg-brass/5" : "border-edge bg-felt hover:border-dust/40"
              }`}
            >
              <div className="flex items-start justify-between gap-2">
                <div className="min-w-0">
                  {e.player && (
                    <div className={`truncate text-[11px] font-semibold tracking-wider uppercase ${e.remote ? "text-luck" : "text-dust"}`}>
                      {rollerName(e)}
                    </div>
                  )}
                  <div className="flex flex-wrap gap-1 empty:hidden">
                    <RollBadges entry={e} />
                  </div>
                  {e.label && <div className="truncate text-sm font-medium text-brass">{e.label}</div>}
                  <div className="truncate font-mono text-sm">{e.notation}</div>
                  <div className="mt-0.5 font-mono text-[10px] text-dust">
                    {e.at.toLocaleTimeString([], { hour: "2-digit", minute: "2-digit", second: "2-digit" })}
                    {" · "}
                    {e.response.drandRound ? `drand #${e.response.drandRound}` : "OS only"}
                  </div>
                </div>
                <span className="shrink-0 font-mono text-2xl leading-none font-black tabular-nums">{e.response.total}</span>
              </div>
              <div className="mt-2 flex flex-wrap gap-1">
                {(e.response.dice ?? []).slice(0, 40).map((d, i) => (
                  <span
                    key={i}
                    title={`d${d.sides}`}
                    className={`rounded border px-1.5 font-mono text-[11px] ${CHIP[faceTone(d)]} ${d.dropped ? "line-through opacity-40" : ""}`}
                  >
                    {isAdded(e.request, e.response.dice ?? [], i) && "added "}
                    {d.subtract && "−"}
                    {dieValues(d).join("→")}
                    {d.set && " chosen"}
                  </span>
                ))}
                {(e.response.dice ?? []).length > 40 && <span className="text-[11px] text-dust">+{(e.response.dice ?? []).length - 40} more</span>}
                {e.response.modifier !== 0 && (
                  <span className="px-1 font-mono text-[11px] text-dust">
                    {e.response.modifier > 0 ? `+${e.response.modifier}` : `−${Math.abs(e.response.modifier)}`}
                  </span>
                )}
              </div>
            </button>
            <div className="mt-1 text-right empty:hidden">
              <RevealButton entry={e} onReveal={onReveal} />
            </div>
          </li>
        ))}
      </ol>
    </aside>
  );
});
