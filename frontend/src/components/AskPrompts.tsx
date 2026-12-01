import { useState } from "react";
import { errText, type RollAsk, type RollRequest } from "../api";
import { askRequest, canHaveAdvantage, type Mode } from "../dice";
import { ModePicker } from "./ModePicker";
import { notation } from "../notation";
import { ROLL_TO, type RollTo } from "../rolls";

interface Props {
  asks: RollAsk[];
  rolling: boolean;
  onRoll: (req: RollRequest, label: string, to: RollTo) => Promise<boolean>;
  onDone: (id: string) => void;
}

export function AskPrompts({ asks, rolling, onRoll, onDone }: Props) {
  if (asks.length === 0) return null;
  return (
    <section aria-label="Rolls the DM asked for" className="max-h-48 shrink-0 overflow-y-auto border-b border-brass/40 bg-brass/10">
      {asks.map((ask) => (
        <Prompt key={ask.id} ask={ask} rolling={rolling} onRoll={onRoll} onDone={onDone} />
      ))}
    </section>
  );
}

function Prompt({ ask, rolling, onRoll, onDone }: Omit<Props, "asks"> & { ask: RollAsk }) {
  const [bonus, setBonus] = useState("");
  const [mode, setMode] = useState<Mode>("normal");
  const [reliable, setReliable] = useState(false);
  const [error, setError] = useState("");
  const to = ask.audience as RollTo;
  const dice = ask.request.dice ?? [];

  const roll = async () => {
    let req: RollRequest;
    try {
      req = askRequest(ask.request, { bonus, mode, reliable });
    } catch (e) {
      setError(errText(e));
      return;
    }
    if (await onRoll(req, ask.label, to)) onDone(ask.id);
  };

  return (
    <div className="flex flex-wrap items-center gap-x-3 gap-y-2 px-4 py-2.5 text-sm md:px-6">
      <span className="min-w-0 flex-1 basis-48">
        <span className="font-semibold text-brass">{ask.from}</span> asks for{" "}
        <span className="font-semibold">{ask.label || "a roll"}</span>{" "}
        <span className="font-mono text-dust">{notation(ask.request)}</span>
        <span className="block text-xs text-dust">{ROLL_TO[to]?.hint}</span>
      </span>
      {dice.some(canHaveAdvantage) && <ModePicker mode={mode} onChange={setMode} />}
      {dice.some((g) => g.sides === 20 && !g.subtract) && (
        <label className="flex items-center gap-1.5 text-xs" title="Reliable Talent">
          <input type="checkbox" className="accent-brass" checked={reliable} onChange={(e) => setReliable(e.target.checked)} />
          9 or lower counts as 10
        </label>
      )}
      <input
        value={bonus}
        onChange={(e) => {
          setBonus(e.target.value);
          setError("");
        }}
        onKeyDown={(e) => e.key === "Enter" && roll()}
        placeholder="+0"
        title="Your bonus. It can include dice, like 5 + 1d4. Add min 18 for a minimum total of 18."
        spellCheck={false}
        autoCapitalize="off"
        aria-label={`Your bonus for ${ask.label || "this roll"}`}
        className="w-28 rounded-lg border border-edge bg-felt px-2 py-1.5 text-center font-mono outline-none focus:border-brass/60"
      />
      <button onClick={roll} disabled={rolling} className="rounded-lg bg-brass px-4 py-1.5 font-semibold text-ink disabled:opacity-40">
        Roll it
      </button>
      <button onClick={() => onDone(ask.id)} className="px-1 py-1.5 text-dust hover:text-chalk" aria-label={`Dismiss ${ask.label || "this request"}`}>
        ×
      </button>
      {error && <p className="w-full text-xs text-fumble">{error}</p>}
    </div>
  );
}
