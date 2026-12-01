import { useState } from "react";
import { errText, KeepMode, type DieGroup } from "../api";
import { canHaveAdvantage, parseRoll, type Mode, type ParsedRoll } from "../dice";
import { DieShape } from "./DieShape";

const LABEL = "text-xs font-semibold tracking-wider text-dust uppercase md:tracking-widest";
const BOX = "rounded-lg border border-edge bg-panel outline-none focus:border-brass/60";

interface Props {
  pool: DieGroup[];
  mode: Mode;
  onChange: (pool: DieGroup[]) => void;
  onCount: (index: number, delta: number) => void;
}

function rulesText(g: DieGroup, mode: Mode): string {
  return [keepText(g, mode), g.min && `at least ${g.min}`].filter(Boolean).join(", ");
}

function keepText(g: DieGroup, mode: Mode): string {
  if (g.twice) return "roll twice";
  if (g.keep) return `keep ${g.keep} ${g.keepCount}`;
  if (mode !== "normal" && canHaveAdvantage(g)) return mode;
  return g.count > 1 ? "keep all" : "";
}

export function PoolEditor({ pool, mode, onChange, onCount }: Props) {
  const [selected, setSelected] = useState<number | null>(null);
  const index = selected !== null && selected < pool.length ? selected : null;

  const update = (change: Partial<DieGroup>) => onChange(pool.map((g, i) => (i === index ? { ...g, ...change } : g)));

  return (
    <div className="space-y-2">
      <div className="flex min-h-[3rem] flex-wrap items-center gap-2 md:min-h-[2.5rem]">
        <span className="mr-1 text-xs font-semibold tracking-widest text-dust uppercase">Pool</span>
        {pool.length === 0 && <span className="text-sm text-dust/70">Empty. Add some dice above.</span>}
        {pool.map((g, i) => {
          const colors = g.subtract ? "border-fumble/50 bg-fumble/10 text-fumble" : "border-brass/40 bg-brass/10 text-brass";
          return (
            <div key={i} className={`flex items-center overflow-hidden rounded-full border ${colors} ${i === index ? "ring-1 ring-brass" : ""}`}>
              <button
                onClick={() => {
                  if (g.count === 1) setSelected(null);
                  onCount(i, -1);
                }}
                className="border-r border-edge py-2 pr-3 pl-3.5 opacity-80 hover:bg-fumble/20 hover:text-fumble active:bg-fumble/20 md:py-1 md:pr-2 md:pl-2.5"
                aria-label={`Remove one d${g.sides}`}
                title={`Remove one d${g.sides}`}
              >
                −
              </button>
              <button
                onClick={() => setSelected(i === index ? null : i)}
                aria-expanded={i === index}
                title="Change how these dice are rolled"
                className="flex items-center gap-1.5 px-2.5 py-2 whitespace-nowrap hover:bg-edge/60 active:bg-edge/60 md:py-1"
              >
                <DieShape sides={g.sides} className="h-4 w-4" strokeWidth={6} />
                <span className="font-mono text-sm font-semibold text-chalk tabular-nums">
                  {g.subtract && "−"}
                  {g.count}d{g.sides}
                </span>
                <span className="text-xs">
                  {rulesText(g, mode)} {i === index ? "▴" : "▾"}
                </span>
              </button>
              <button
                onClick={() => onCount(i, 1)}
                className="border-l border-edge py-2 pr-3.5 pl-3 opacity-80 hover:bg-brass/20 hover:text-brass active:bg-brass/20 md:py-1 md:pr-2.5 md:pl-2"
                aria-label={`Add one d${g.sides}`}
                title={`Add one d${g.sides}`}
              >
                +
              </button>
            </div>
          );
        })}
        {pool.length > 0 && (
          <button onClick={() => onChange([])} className="ml-1 rounded-full px-3 py-1 text-xs text-dust hover:bg-edge hover:text-chalk">
            Clear
          </button>
        )}
      </div>
      {index !== null && <GroupSettings group={pool[index]} onChange={update} />}
    </div>
  );
}

function GroupSettings({ group: g, onChange }: { group: DieGroup; onChange: (change: Partial<DieGroup>) => void }) {
  const keep = g.keep ?? KeepMode.KeepAll;
  return (
    <div className="flex flex-wrap items-center gap-x-4 gap-y-2 rounded-lg border border-edge bg-panel/60 px-3 py-2 text-sm">
      <span className="font-mono font-semibold">
        {g.count}d{g.sides}
      </span>
      {(g.count > 1 || g.keep) && !g.twice && (
        <label className="flex items-center gap-2">
          <span className={LABEL}>Keep</span>
          <select
            value={keep}
            onChange={(e) => {
              const mode = e.target.value as KeepMode;
              const keepCount = g.keepCount ?? Math.max(1, g.count - 1);
              onChange(mode === KeepMode.KeepAll ? { keep: undefined, keepCount: undefined } : { keep: mode, keepCount });
            }}
            className={`${BOX} px-2 py-1.5`}
          >
            <option value={KeepMode.KeepAll}>All</option>
            <option value={KeepMode.KeepHighest}>Highest</option>
            <option value={KeepMode.KeepLowest}>Lowest</option>
          </select>
        </label>
      )}
      {g.keep && (
        <input
          type="number"
          inputMode="numeric"
          min={1}
          max={g.count}
          value={g.keepCount}
          onChange={(e) => onChange({ keepCount: Math.min(g.count, Math.max(1, Math.trunc(Number(e.target.value)) || 1)) })}
          className={`${BOX} w-14 py-1.5 text-center font-mono`}
          aria-label="How many to keep"
        />
      )}
      <label className="flex items-center gap-2">
        <span className={LABEL}>Counts as at least</span>
        <input
          type="number"
          inputMode="numeric"
          min={1}
          max={g.sides}
          value={g.min ?? ""}
          placeholder="1"
          onChange={(e) => {
            const min = Math.min(g.sides, Math.trunc(Number(e.target.value)) || 0);
            onChange({ min: min > 1 ? min : undefined });
          }}
          title="Lower rolls count as this number"
          className={`${BOX} w-16 py-1.5 text-center font-mono`}
        />
        <span className="text-dust">{g.sides === 20 ? "(Reliable Talent: 10)" : "(Great Weapon Fighting: 3)"}</span>
      </label>
      {!g.keep && g.sides !== 20 && (
        <label className="flex items-center gap-2">
          <input
            type="checkbox"
            className="accent-brass"
            checked={g.twice ?? false}
            onChange={(e) => onChange({ twice: e.target.checked || undefined })}
          />
          Roll twice, use the higher total <span className="text-dust">(Savage Attacker)</span>
        </label>
      )}
      <label className="flex items-center gap-2">
        <input
          type="checkbox"
          className="accent-brass"
          checked={g.subtract ?? false}
          onChange={(e) => onChange({ subtract: e.target.checked || undefined })}
        />
        Subtract <span className="text-dust">(like Bane)</span>
      </label>
    </div>
  );
}

export function TypedRoll({ onRoll }: { onRoll: (roll: ParsedRoll) => void }) {
  const [text, setText] = useState("");
  const [error, setError] = useState("");

  const submit = () => {
    if (!text.trim()) return;
    try {
      onRoll(parseRoll(text));
      setText("");
      setError("");
    } catch (e) {
      setError(errText(e));
    }
  };

  return (
    <div className="min-w-0 flex-1 basis-56">
      <div className="flex overflow-hidden rounded-lg border border-edge bg-panel focus-within:border-brass/60">
      <input
        value={text}
        onChange={(e) => {
          setText(e.target.value);
          setError("");
        }}
        onKeyDown={(e) => e.key === "Enter" && submit()}
        placeholder="Or type a roll: 1d20adv + 1d4 + 5"
        spellCheck={false}
        autoCapitalize="off"
        autoComplete="off"
        enterKeyHint="go"
        aria-label="Type a roll"
        className="min-w-0 flex-1 bg-transparent px-3 py-2 font-mono text-sm outline-none placeholder:font-sans placeholder:text-dust/50 md:py-1.5"
      />
      {text.trim() && (
        <button onClick={submit} className="border-l border-edge px-3 text-sm text-brass hover:bg-edge active:bg-edge">
          Roll
        </button>
      )}
      </div>
      {error && <p className="mt-1 text-xs text-fumble">{error}</p>}
    </div>
  );
}
