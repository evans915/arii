import { useState } from "react";
import { errText, type Combat, type Combatant, type RollRequest } from "../api";
import { initiativeRequest, nextUp } from "../combat";
import type { Mode } from "../dice";
import { ModePicker } from "./ModePicker";

const BONUS_KEY = "arii.initiativeBonus";

function loadBonus(): string {
  try {
    return localStorage.getItem(BONUS_KEY) ?? "";
  } catch {
    return "";
  }
}

function saveBonus(bonus: string) {
  try {
    localStorage.setItem(BONUS_KEY, bonus);
  } catch {
  }
}

interface Props {
  combat: Combat;
  me: Combatant;
  sent: boolean;
  rolling: boolean;
  reconnecting: boolean;
  onRoll: (req: RollRequest) => void;
  onEndTurn: () => void;
}

export function CombatBanner({ combat, me, sent, rolling, reconnecting, onRoll, onEndTurn }: Props) {
  if (!me.ready) return <InitiativePrompt sent={sent} rolling={rolling} onRoll={onRoll} />;

  if (combat.turn === me.id) {
    return (
      <section aria-label="Your turn" className="flex shrink-0 items-center gap-3 border-b border-luck/50 bg-luck/15 px-4 py-2.5 md:px-6">
        <span className="min-w-0 flex-1">
          <span className="font-semibold text-luck">It's your turn!</span> <span className="text-sm text-dust">Round {combat.round}</span>
        </span>
        <button onClick={onEndTurn} disabled={reconnecting} className="rounded-lg bg-luck px-4 py-1.5 text-sm font-semibold text-ink disabled:opacity-40">
          {reconnecting ? "Reconnecting…" : "End turn"}
        </button>
      </section>
    );
  }
  if (nextUp(combat)?.id === me.id) {
    return (
      <section aria-label="You're next" className="shrink-0 border-b border-edge bg-panel px-4 py-1.5 text-center text-sm text-luck">
        You're up next
      </section>
    );
  }
  return null;
}

function InitiativePrompt({ sent, rolling, onRoll }: Pick<Props, "sent" | "rolling" | "onRoll">) {
  const [bonus, setBonus] = useState(loadBonus);
  const [mode, setMode] = useState<Mode>("normal");
  const [error, setError] = useState("");

  if (sent) {
    return (
      <section aria-label="Initiative" className="shrink-0 border-b border-brass/40 bg-brass/10 px-4 py-2.5 text-center text-sm text-brass">
        Initiative rolled. Sending it to the host…
      </section>
    );
  }

  const roll = () => {
    try {
      const req = initiativeRequest(bonus, mode);
      saveBonus(bonus.trim());
      onRoll(req);
    } catch (e) {
      setError(errText(e));
    }
  };

  return (
    <section
      aria-label="Roll initiative"
      className="flex shrink-0 flex-wrap items-center gap-x-3 gap-y-2 border-b border-brass/50 bg-brass/15 px-4 py-2.5 text-sm md:px-6"
    >
      <span className="min-w-0 flex-1 basis-40 text-base font-semibold text-brass">Roll for initiative!</span>
      <ModePicker mode={mode} onChange={setMode} />
      <label className="flex items-center gap-2">
        Bonus
        <input
          value={bonus}
          onChange={(e) => {
            setBonus(e.target.value);
            setError("");
          }}
          onKeyDown={(e) => e.key === "Enter" && roll()}
          placeholder="+0"
          title="Your initiative bonus. It can include dice, like 3 + 1d4."
          autoCapitalize="off"
          aria-label="Initiative bonus"
          className="w-20 rounded-lg border border-edge bg-felt px-2 py-1.5 text-center font-mono outline-none focus:border-brass/60"
        />
      </label>
      <button onClick={roll} disabled={rolling} className="rounded-lg bg-brass px-4 py-1.5 font-semibold text-ink disabled:opacity-40">
        Roll initiative
      </button>
      {error && <p className="w-full text-xs text-fumble">{error}</p>}
    </section>
  );
}
