import { useEffect, useRef, useState } from "react";
import { CombatOp, errText, SessionRole, type Combat, type Combatant, type CombatChange, type RollRequest, type SessionState } from "../api";
import { initiativeRequest } from "../combat";
import { MAX_NAME_LENGTH } from "../limits";
import { isDM } from "../rolls";
import { Confirm } from "./Confirm";

const MAX_COUNT = 20;
const BOX = "rounded-lg border border-edge bg-felt px-2 py-1.5 outline-none focus:border-brass/60";
const TAG = "shrink-0 rounded border px-1.5 text-[10px] font-semibold tracking-wider uppercase";

export interface NewFighters {
  name: string;
  count: number;
  initiative: number | RollRequest;
  together: boolean;
  hidden: boolean;
}

interface Props {
  state: SessionState;
  combat: Combat;
  onChange: (change: CombatChange) => void;
  onAdd: (fighters: NewFighters) => Promise<boolean>;
  hiddenOnPhone: boolean;
}

export function CombatPanel({ state, combat, onChange, onAdd, hiddenOnPhone }: Props) {
  const dm = isDM(state);
  const order = combat.order ?? [];
  const waiting = order.filter((c) => !c.ready);
  const started = combat.round > 0;
  const outdated = (state.members ?? []).filter((m) => !m.combat && !m.dm).map((m) => m.name);
  const turn = { id: combat.turn, round: combat.round };

  return (
    <aside
      aria-label="Combat"
      className={`${hiddenOnPhone ? "hidden" : "flex"} min-h-0 w-full flex-1 flex-col border-edge bg-panel/60 md:flex md:max-h-[65%] md:flex-none md:border-b`}
    >
      <div className="flex items-center justify-between gap-2 px-4 py-3">
        <h2 className="text-xs font-semibold tracking-widest text-brass uppercase">{started ? `Combat · Round ${combat.round}` : "Combat · Initiative"}</h2>
        {(dm || (!state.dmId && state.role === SessionRole.RoleHost)) && (
          <span className="text-xs">
            <Confirm label="End combat" onConfirm={() => onChange({ op: CombatOp.CombatEnd })} />
          </span>
        )}
      </div>

      {dm && (
        <div className="space-y-2 px-3 pb-2 text-sm">
          {started ? (
            <div className="flex gap-2">
              <button
                onClick={() => onChange({ op: CombatOp.CombatPrevious, ...turn })}
                disabled={!combat.turn}
                className="rounded-lg border border-edge px-3 py-1.5 text-dust hover:text-chalk disabled:opacity-40"
              >
                Back
              </button>
              <button
                onClick={() => onChange({ op: CombatOp.CombatNext, ...turn })}
                disabled={!combat.turn}
                className="flex-1 rounded-lg bg-brass py-1.5 font-semibold text-ink disabled:opacity-40"
              >
                Next turn
              </button>
            </div>
          ) : (
            <>
              <button
                onClick={() => onChange({ op: CombatOp.CombatBegin })}
                disabled={order.length === 0 || waiting.length > 0}
                className="w-full rounded-lg bg-brass py-1.5 font-semibold text-ink disabled:opacity-40"
              >
                Start round 1
              </button>
              {waiting.length > 0 && (
                <p className="text-xs text-dust">
                  Waiting for {waiting.map((c) => c.name).join(", ")}. If someone can't roll, type their initiative or remove them.
                </p>
              )}
            </>
          )}
          <AddFighters onAdd={onAdd} />
          {outdated.length > 0 && <p className="text-xs text-dust">{outdated.join(", ")} can't join in until they update arii. You can add them above.</p>}
        </div>
      )}

      <ol className="min-h-0 flex-1 space-y-1 overflow-y-auto px-3 pb-3">
        {order.length === 0 && <li className="px-1 text-sm text-dust/70">Nobody's here yet.</li>}
        {started && !combat.turn && <li className="px-1 text-sm text-dust">{dm ? "Nobody has an initiative yet." : "Waiting for the DM…"}</li>}
        {order.map((c) => (
          <Row key={c.id} c={c} turn={c.id === combat.turn} self={c.playerId === state.selfId && c.playerId !== undefined} dm={dm} onChange={onChange} />
        ))}
      </ol>
    </aside>
  );
}

interface RowProps {
  c: Combatant;
  turn: boolean;
  self: boolean;
  dm: boolean;
  onChange: Props["onChange"];
}

function Row({ c, turn, self, dm, onChange }: RowProps) {
  const link = "text-dust hover:text-chalk active:text-chalk";
  const ref = useRef<HTMLLIElement>(null);
  useEffect(() => {
    if (turn) ref.current?.scrollIntoView({ block: "nearest" });
  }, [turn]);
  return (
    <li
      ref={ref}
      aria-current={turn ? "true" : undefined}
      className={`rounded-lg border px-2.5 py-1.5 text-sm ${turn ? "border-luck/70 bg-luck/10" : "border-transparent bg-felt"} ${c.ready ? "" : "opacity-70"}`}
    >
      <div className="flex items-center gap-2">
        {dm ? (
          <InitiativeInput key={String(c.initiative)} c={c} onSet={(initiative) => onChange({ op: CombatOp.CombatSet, id: c.id, initiative })} />
        ) : (
          <span className="w-7 shrink-0 text-center font-mono font-semibold text-brass tabular-nums">{c.initiative ?? ""}</span>
        )}
        <span className={`min-w-0 flex-1 truncate ${turn ? "font-semibold text-luck" : ""}`}>
          {c.name}
          {self && <span className="font-normal text-dust"> (you)</span>}
        </span>
        {c.hidden && <span className={`${TAG} border-fumble/50 text-fumble`}>Hidden</span>}
        {c.away && <span className={`${TAG} border-edge text-dust`}>Away</span>}
        {!c.ready && <span className={`${TAG} border-brass/50 text-brass`}>Rolling</span>}
      </div>
      {dm && (
        <div className="mt-1 flex flex-wrap gap-x-3.5 gap-y-1 text-xs">
          {c.ready && (
            <>
              <button onClick={() => onChange({ op: CombatOp.CombatMove, id: c.id, by: -1 })} className={link} aria-label={`Move ${c.name} up`}>
                ▲ Up
              </button>
              <button onClick={() => onChange({ op: CombatOp.CombatMove, id: c.id, by: 1 })} className={link} aria-label={`Move ${c.name} down`}>
                ▼ Down
              </button>
            </>
          )}
          {!c.playerId && (
            <button onClick={() => onChange({ op: CombatOp.CombatHide, id: c.id, hidden: !c.hidden })} className={link}>
              {c.hidden ? "Show to players" : "Hide"}
            </button>
          )}
          {c.playerId && c.ready && (
            <button onClick={() => onChange({ op: CombatOp.CombatReroll, id: c.id })} className={link}>
              Roll again
            </button>
          )}
          <Confirm label="Remove" onConfirm={() => onChange({ op: CombatOp.CombatRemove, id: c.id })} />
        </div>
      )}
    </li>
  );
}

function InitiativeInput({ c, onSet }: { c: Combatant; onSet: (initiative: number) => void }) {
  const saved = c.initiative === null ? "" : String(c.initiative);
  const [text, setText] = useState(saved);
  const save = () => {
    const n = Number(text);
    if (text.trim() === saved) return;
    if (text.trim() !== "" && Number.isInteger(n)) onSet(n);
    else setText(saved);
  };
  return (
    <input
      type="number"
      value={text}
      onChange={(e) => setText(e.target.value)}
      onBlur={save}
      onKeyDown={(e) => {
        if (e.key === "Enter") e.currentTarget.blur();
      }}
      placeholder="?"
      title="Type to change it"
      aria-label={`${c.name}'s initiative`}
      className="w-11 shrink-0 rounded border border-edge bg-panel px-1 py-0.5 text-center font-mono font-semibold text-brass outline-none focus:border-brass/60"
    />
  );
}

function AddFighters({ onAdd }: Pick<Props, "onAdd">) {
  const [open, setOpen] = useState(false);
  const [name, setName] = useState("");
  const [count, setCount] = useState("1");
  const [rolled, setRolled] = useState(true);
  const [value, setValue] = useState("");
  const [together, setTogether] = useState(false);
  const [hidden, setHidden] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  const many = Math.min(MAX_COUNT, Math.max(1, Math.trunc(Number(count)) || 1));

  const add = async () => {
    if (!name.trim() || busy) return;
    let initiative: number | RollRequest;
    try {
      initiative = rolled ? initiativeRequest(value, "normal") : Number(value);
      if (typeof initiative === "number" && (value.trim() === "" || !Number.isInteger(initiative))) throw new Error("Type their initiative as a whole number");
    } catch (e) {
      setError(errText(e));
      return;
    }
    setError("");
    setBusy(true);
    if (await onAdd({ name, count: many, initiative, together: together && many > 1, hidden })) {
      setName("");
      setCount("1");
      setValue("");
    }
    setBusy(false);
  };

  if (!open) {
    return (
      <button
        onClick={() => setOpen(true)}
        className="w-full rounded-lg border border-dashed border-edge py-1.5 text-dust hover:border-brass/60 hover:text-chalk"
      >
        + Add monsters or NPCs
      </button>
    );
  }

  const onKey = (e: React.KeyboardEvent) => {
    if (e.key === "Enter") void add();
    if (e.key === "Escape") setOpen(false);
  };
  const choice = (on: boolean) => `flex-1 rounded-full py-1 text-xs font-medium ${on ? "bg-brass text-ink" : "text-dust hover:text-chalk"}`;

  return (
    <div className="space-y-2 rounded-lg border border-edge bg-panel p-2.5">
      <div className="flex gap-2">
        <input
          autoFocus
          value={name}
          onChange={(e) => setName(e.target.value)}
          onKeyDown={onKey}
          maxLength={MAX_NAME_LENGTH}
          placeholder="Name (e.g. Goblin)"
          aria-label="Name of who to add"
          className={`${BOX} min-w-0 flex-1`}
        />
        <label className="flex items-center gap-1 text-dust">
          ×
          <input
            type="number"
            min={1}
            max={MAX_COUNT}
            value={count}
            onChange={(e) => setCount(e.target.value)}
            onKeyDown={onKey}
            aria-label="How many"
            className={`${BOX} w-14 text-center font-mono text-chalk`}
          />
        </label>
      </div>
      <div className="flex items-center gap-2">
        <div role="group" aria-label="Initiative" className="flex flex-1 rounded-full border border-edge p-0.5">
          <button onClick={() => setRolled(true)} aria-pressed={rolled} className={choice(rolled)}>
            Roll for them
          </button>
          <button onClick={() => setRolled(false)} aria-pressed={!rolled} className={choice(!rolled)}>
            Set it
          </button>
        </div>
        <input
          value={value}
          onChange={(e) => {
            setValue(e.target.value);
            setError("");
          }}
          onKeyDown={onKey}
          placeholder={rolled ? "Bonus" : "Initiative"}
          aria-label={rolled ? "Their initiative bonus" : "Their initiative"}
          className={`${BOX} w-20 text-center font-mono placeholder:font-sans`}
        />
      </div>
      <div className="flex flex-wrap gap-x-4 gap-y-1 text-xs">
        <label className="flex items-center gap-1.5">
          <input type="checkbox" className="accent-brass" checked={hidden} onChange={(e) => setHidden(e.target.checked)} />
          Hidden from players
        </label>
        {rolled && many > 1 && (
          <label className="flex items-center gap-1.5">
            <input type="checkbox" className="accent-brass" checked={together} onChange={(e) => setTogether(e.target.checked)} />
            One roll for the group
          </label>
        )}
      </div>
      {error && <p className="text-xs text-fumble">{error}</p>}
      <div className="flex gap-2">
        <button onClick={() => setOpen(false)} className="flex-1 rounded-lg border border-edge py-1.5 text-dust hover:text-chalk">
          Close
        </button>
        <button onClick={add} disabled={!name.trim() || busy} className="flex-1 rounded-lg bg-brass py-1.5 font-semibold text-ink disabled:opacity-40">
          {many > 1 ? `Add ${many}` : "Add"}
        </button>
      </div>
    </div>
  );
}
