import { useState } from "react";
import { Audience, errText, Session, type RollRequest, type SessionState } from "../api";
import { MAX_LABEL_LENGTH } from "../limits";
import { notation } from "../notation";
import { ROLL_TO, type RollTo } from "../rolls";
import { useDismiss } from "../useDismiss";

const AUDIENCES: RollTo[] = [Audience.AudienceEveryone, Audience.AudienceDM, Audience.AudienceBlind];
const HEADING = "text-xs font-semibold tracking-widest text-dust uppercase";

interface Props {
  state: SessionState;
  request: RollRequest | null;
  onClose: () => void;
}

export function AskForm({ state, request, onClose }: Props) {
  const ref = useDismiss(true, onClose);
  const [label, setLabel] = useState("");
  const [audience, setAudience] = useState<RollTo>(Audience.AudienceEveryone);
  const [skipped, setSkipped] = useState<string[]>([]);
  const [error, setError] = useState("");

  const roll = request && { ...request, modifier: 0, floor: undefined };
  const players = (state.members ?? []).filter((m) => m.id !== state.selfId);
  const to = players.filter((m) => m.dmMode && !skipped.includes(m.id)).map((m) => m.id);

  const send = async () => {
    if (!roll || to.length === 0) return;
    try {
      await Session.AskForRoll(label.trim(), roll, audience as Audience, to);
      onClose();
    } catch (e) {
      setError(errText(e));
    }
  };

  return (
    <div className="fixed inset-0 z-40 flex items-center justify-center bg-black/60 p-4">
      <div
        ref={ref}
        role="dialog"
        aria-label="Ask for a roll"
        className="max-h-full w-full max-w-sm space-y-4 overflow-y-auto rounded-xl border border-edge bg-panel p-4 text-sm"
      >
        <div className="flex items-baseline justify-between gap-3">
          <h2 className="font-semibold">Ask for a roll</h2>
          <span className="truncate font-mono text-brass">{roll ? notation(roll) : "No dice"}</span>
        </div>
        <p className="text-xs text-dust">
          {roll ? "This is the roll you have set up. Players add their own bonus." : "Set up the dice first, then come back here."}
        </p>

        <input
          autoFocus
          value={label}
          onChange={(e) => setLabel(e.target.value)}
          onKeyDown={(e) => e.key === "Enter" && send()}
          maxLength={MAX_LABEL_LENGTH}
          placeholder="What's it for? (e.g. Perception)"
          aria-label="What the roll is for"
          className="w-full rounded-lg border border-edge bg-felt px-3 py-2 outline-none placeholder:text-dust/50 focus:border-brass/60"
        />

        <div>
          <span className={HEADING}>Who sees the result</span>
          <div className="mt-1 grid grid-cols-3 gap-1 rounded-full border border-edge p-1">
            {AUDIENCES.map((a) => (
              <button
                key={a}
                onClick={() => setAudience(a)}
                aria-pressed={a === audience}
                className={`rounded-full py-1.5 text-xs font-medium ${a === audience ? "bg-brass text-ink" : "text-dust hover:text-chalk"}`}
              >
                {ROLL_TO[a].label}
              </button>
            ))}
          </div>
        </div>

        <div>
          <span className={HEADING}>Players</span>
          {players.length === 0 && <p className="mt-1 text-dust">Nobody else is here yet.</p>}
          <div className="mt-1 max-h-40 overflow-y-auto">
            {players.map((m) => (
              <label key={m.id} className={`flex items-center gap-2 py-1.5 ${m.dmMode ? "" : "text-dust/60"}`}>
                <input
                  type="checkbox"
                  className="accent-brass"
                  disabled={!m.dmMode}
                  checked={to.includes(m.id)}
                  onChange={() => setSkipped((s) => (s.includes(m.id) ? s.filter((id) => id !== m.id) : [...s, m.id]))}
                />
                <span className="truncate">
                  {m.name}
                  {!m.dmMode && " (needs to update arii)"}
                </span>
              </label>
            ))}
          </div>
        </div>

        {error && <p className="text-fumble">{error}</p>}
        <div className="flex gap-2">
          <button onClick={onClose} className="flex-1 rounded-lg border border-edge py-2 text-dust hover:text-chalk">
            Cancel
          </button>
          <button
            onClick={send}
            disabled={!roll || to.length === 0}
            className="flex-1 rounded-lg bg-gradient-to-b from-brass to-brass-deep py-2 font-semibold text-ink disabled:opacity-40"
          >
            Ask
          </button>
        </div>
      </div>
    </div>
  );
}
