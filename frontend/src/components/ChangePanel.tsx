import { useState } from "react";
import { errText, type DieResult, type RollChange } from "../api";
import { parseBonus } from "../dice";

const BUTTON = "rounded-lg border border-brass/50 px-3 py-1.5 font-semibold text-brass hover:bg-brass/10 disabled:opacity-40";
const INPUT = "rounded-lg border border-edge bg-felt px-2 py-1.5 text-center font-mono outline-none focus:border-brass/60";

interface Props {
  dice: DieResult[];
  picked: number[];
  onChange: (change: RollChange) => Promise<void>;
  onClose: () => void;
}

export function ChangePanel({ dice, picked, onChange, onClose }: Props) {
  const [bonus, setBonus] = useState("");
  const [number, setNumber] = useState("20");
  const [error, setError] = useState("");

  const send = (make: () => RollChange) => {
    setError("");
    // Put make() in here so its errors are shown too.
    Promise.resolve()
      .then(() => onChange(make()))
      .catch((e) => setError(errText(e)));
  };
  const add = () =>
    send(() => {
      const { pool, modifier, floor } = parseBonus(bonus);
      if (floor !== undefined) throw new Error("Set a minimum total before you roll");
      return { add: pool, addModifier: modifier };
    });

  const only = picked.length === 1 ? picked[0] : undefined;
  return (
    <div className="w-full max-w-md space-y-2 rounded-xl border border-brass/40 bg-panel p-3 text-sm">
      <p className="text-center text-xs font-semibold">To reroll, select your dice above.</p>
      <div className="flex flex-wrap items-center justify-center gap-2">
        <button onClick={() => send(() => ({ reroll: picked }))} disabled={picked.length === 0} className={BUTTON}>
          {picked.length > 1 ? `Reroll ${picked.length} dice` : "Reroll die"}
        </button>
        {only !== undefined && dice[only]?.sides === 20 && (
          <span className="flex items-center gap-1.5">
            or
            <button onClick={() => send(() => ({ set: { die: only, value: Math.trunc(Number(number)) || 0 } }))} className={BUTTON}>
              Change to
            </button>
            <input
              type="number"
              inputMode="numeric"
              min={1}
              max={20}
              value={number}
              onChange={(e) => setNumber(e.target.value)}
              aria-label="New number for the d20"
              className={`${INPUT} w-14`}
            />
          </span>
        )}
      </div>
      <div className="flex items-center justify-center gap-2 border-t border-edge pt-2">
        <input
          value={bonus}
          onChange={(e) => {
            setBonus(e.target.value);
            setError("");
          }}
          onKeyDown={(e) => e.key === "Enter" && add()}
          placeholder="1d8, -1d4 or 5"
          spellCheck={false}
          autoCapitalize="off"
          aria-label="Dice or a number to add"
          className={`${INPUT} min-w-0 flex-1`}
        />
        <button onClick={add} disabled={!bonus.trim()} className={BUTTON}>
          Add
        </button>
        <button onClick={onClose} className="px-1 py-1.5 text-dust hover:text-chalk">
          Cancel
        </button>
      </div>
      {error && <p className="text-center text-xs text-fumble first-letter:uppercase">{error}</p>}
    </div>
  );
}
