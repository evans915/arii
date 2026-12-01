import { MAX_NAME_LENGTH } from "../limits";
import { ROLL_TO, type RollTo } from "../rolls";

interface Props {
  options: RollTo[];
  value: RollTo;
  onChange: (to: RollTo) => void;
  dm?: { npc: string; onNpc: (name: string) => void; onAsk: () => void; onCombat?: () => void };
}

export function RollControls({ options, value, onChange, dm }: Props) {
  const valid = options.includes(value);
  if (options.length === 1 && valid) return null;
  return (
    <div className="flex flex-wrap items-center justify-center gap-2 text-xs">
      {!valid && <span className="w-full text-center text-brass">The DM changed. Choose who sees your rolls:</span>}
      <div role="group" aria-label="Who sees your rolls" className="flex gap-1 rounded-full border border-edge bg-panel p-1">
        {options.map((to) => (
          <button
            key={to}
            onClick={() => onChange(to)}
            aria-pressed={to === value}
            title={ROLL_TO[to].hint}
            className={`rounded-full px-3 py-1.5 font-medium transition md:py-1 ${
              to !== value ? "text-dust hover:text-chalk" : to === "private" ? "bg-fumble text-ink" : "bg-brass text-ink"
            }`}
          >
            {ROLL_TO[to].label}
          </button>
        ))}
      </div>
      {dm && (
        <>
          <input
            value={dm.npc}
            onChange={(e) => dm.onNpc(e.target.value)}
            maxLength={MAX_NAME_LENGTH}
            placeholder="Roll as… (NPC)"
            aria-label="NPC to roll as"
            className="w-32 rounded-lg border border-edge bg-panel px-2.5 py-1.5 outline-none placeholder:text-dust/60 focus:border-brass/60"
          />
          <button onClick={dm.onAsk} className="rounded-lg border border-edge px-2.5 py-1.5 text-dust hover:border-brass/60 hover:text-chalk">
            Ask for a roll
          </button>
          {dm.onCombat && (
            <button onClick={dm.onCombat} className="rounded-lg border border-brass/50 px-2.5 py-1.5 font-semibold text-brass hover:bg-brass/10">
              Start combat
            </button>
          )}
        </>
      )}
    </div>
  );
}
