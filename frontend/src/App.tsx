import { useCallback, useEffect, useRef, useState } from "react";
import {
  Audience,
  CombatOp,
  errText,
  Events,
  Roller,
  Session,
  SessionAsk,
  SessionBlind,
  SessionError,
  SessionHistory,
  SessionRevealed,
  SessionRole,
  SessionRoll,
  SessionStateChanged,
  type CombatChange,
  type DieGroup,
  type JoinResult,
  type NewCombatant,
  type RollAsk,
  type RollChange,
  type RollEvent,
  type RollRequest,
  type SessionState,
  type SharedRoll,
} from "./api";
import { IDLE_SESSION } from "./idle";
import { AboutButton } from "./components/AboutDialog";
import { SessionPanel } from "./components/SessionPanel";
import { DieShape } from "./components/DieShape";
import { modalOpen } from "./components/Modal";
import { ResultStage } from "./components/ResultStage";
import { HistoryPanel } from "./components/HistoryPanel";
import { StatusPill } from "./components/StatusPill";
import { PresetBar } from "./components/PresetBar";
import { AskForm } from "./components/AskForm";
import { AskPrompts } from "./components/AskPrompts";
import { CombatBanner } from "./components/CombatBanner";
import { CombatPanel, type NewFighters } from "./components/CombatPanel";
import { PoolEditor, TypedRoll } from "./components/PoolEditor";
import { RollBadges } from "./components/RollBadges";
import { RollControls } from "./components/RollControls";
import { combatantNames, findPlayer } from "./combat";
import { buildRequest, canHaveAdvantage, critical, damageRequest, rollsOf, type Mode, type ParsedRoll } from "./dice";
import { newId } from "./id";
import { clampModifier, MAX_DICE_PER_ROLL, MAX_MODIFIER, MAX_SIDES } from "./limits";
import { haptic, hasBackend } from "./native";
import { notation } from "./notation";
import { loadPresets, savePresets, type Preset } from "./presets";
import {
  canChange,
  isDM,
  mergeHistory,
  newerVersion,
  remoteEntry,
  ROLL_TO,
  rollerName,
  rollOptions,
  type Damage,
  type HistoryEntry,
  type RollTo,
} from "./rolls";

const STANDARD_DICE = [4, 6, 8, 10, 12, 20, 100];
const HISTORY_LIMIT = 100;
const ASK_LIMIT = 5;

const MODES: { id: Mode; label: string; hint: string }[] = [
  { id: "normal", label: "Normal", hint: "Roll the pool as it is" },
  { id: "advantage", label: "Advantage", hint: "Roll each d20 twice and keep the higher. Other dice are rolled as usual." },
  { id: "disadvantage", label: "Disadvantage", hint: "Roll each d20 twice and keep the lower. Other dice are rolled as usual." },
];

const addToHistory = (history: HistoryEntry[], ...entries: HistoryEntry[]) => mergeHistory(history, entries, HISTORY_LIMIT);

interface RollOptions {
  request?: RollRequest;
  label?: string;
  to?: RollTo;
  damage?: Damage;
  share?: (roll: SharedRoll) => Promise<void>;
}

const toShare = ({ label, request, response, as, ref }: HistoryEntry): SharedRoll => ({ label: label ?? "", request, response, as, ref });

type Tab = "roll" | "combat" | "history";
const TAB_NAMES: Record<Tab, string> = { roll: "Roll", combat: "Combat", history: "History" };

const sleep = (ms: number) => new Promise((r) => setTimeout(r, ms));

export default function App() {
  const [pool, setPoolOnly] = useState<DieGroup[]>([{ count: 1, sides: 20 }]);
  const [modifier, setModifier] = useState(0);
  const [floor, setFloor] = useState<number | undefined>();
  const [mode, setMode] = useState<Mode>("normal");
  const [customSides, setCustomSides] = useState("");
  const [current, setCurrent] = useState<HistoryEntry | null>(null);
  const [history, setHistory] = useState<HistoryEntry[]>([]);
  const [rolling, setRolling] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [presets, setPresets] = useState<Preset[]>(loadPresets);
  const [sessionState, setSessionState] = useState<SessionState>(IDLE_SESSION);
  const [rollTo, setRollTo] = useState<RollTo>(Audience.AudienceEveryone);
  const [notice, setNotice] = useState("");
  const [asks, setAsks] = useState<RollAsk[]>([]);
  const [npc, setNpc] = useState("");
  const [asking, setAsking] = useState(false);
  const [sentInitiative, setSentInitiative] = useState("");
  const [tab, setTab] = useState<Tab>("roll");
  const [unseen, setUnseen] = useState(0);
  const [toast, setToast] = useState<HistoryEntry | null>(null);
  const tabRef = useRef(tab);
  tabRef.current = tab;
  const mainRef = useRef<HTMLElement>(null);
  const rollingRef = useRef(false);
  const nextId = useRef(1);
  const wasDM = useRef(false);
  const wasInSession = useRef(false);
  const lastCombat = useRef("");

  const inSession = sessionState.role !== SessionRole.RoleNone;
  const dm = isDM(sessionState);
  const options = rollOptions(sessionState);
  const combat = sessionState.combat;
  const me = findPlayer(combat, sessionState.selfId);
  const myTurn = combat && me && combat.turn === me.id ? `${combat.id}/${combat.round}` : "";
  const poolSize = pool.reduce((s, g) => s + rollsOf(g), 0);
  const request = buildRequest(pool, modifier, mode, floor);

  useEffect(() => savePresets(presets), [presets]);

  const chooseRollTo = (to: RollTo) => {
    setRollTo(to);
    Session.KeepRollTo(to).catch(() => {});
  };

  const updateEntries = (update: (e: HistoryEntry) => HistoryEntry) => {
    setHistory((h) => h.map(update));
    setCurrent((e) => e && update(e));
  };

  const applyState = (s: SessionState) => {
    const nowDM = isDM(s);
    const nowInSession = s.role !== SessionRole.RoleNone;
    if (nowInSession && !wasInSession.current && s.rollTo in ROLL_TO) setRollTo(s.rollTo as RollTo);
    // The next host won't have these rolls.
    if (!nowInSession && wasInSession.current) updateEntries((e) => (e.ref ? { ...e, ref: undefined, canReveal: false, shared: false } : e));
    wasInSession.current = nowInSession;
    // You can reveal a private roll, but you can't take back a shared one.
    if (nowDM && !wasDM.current) chooseRollTo("private");
    if (!nowDM) {
      setNpc("");
      setAsking(false);
    }
    // Never reset this during a session, the next roll could go to everyone.
    if (!nowInSession) {
      setRollTo(Audience.AudienceEveryone);
      setAsks([]);
      setNotice("");
    }
    const combatId = s.combat?.id ?? "";
    if (combatId && combatId !== lastCombat.current && nowDM) setTab("combat");
    if (!combatId) setTab((t) => (t === "combat" ? "roll" : t));
    lastCombat.current = combatId;
    wasDM.current = nowDM;
    setSessionState(s);
  };

  const receive = (entry: HistoryEntry) => {
    setHistory((h) => addToHistory(h, entry));
    setCurrent((e) => e && newerVersion(e, [entry]));
    if (tabRef.current !== "history") {
      setUnseen((n) => n + 1);
      setToast(entry);
    }
  };

  useEffect(() => {
    Session.State().then(applyState).catch(() => {});
    const offs = [
      Events.On(SessionStateChanged, (ev) => applyState(ev.data)),
      Events.On(SessionRoll, (ev) => receive(remoteEntry(nextId.current++, ev.data))),
      Events.On(SessionError, (ev) => {
        setNotice("");
        setError(ev.data || null);
      }),
      Events.On(SessionHistory, (ev) => addPast(ev.data ?? [])),
      Events.On(SessionAsk, (ev) => setAsks((a) => [ev.data, ...a].slice(0, ASK_LIMIT))),
      Events.On(SessionBlind, async (ev) => {
        const { id, player, label, request: req } = ev.data;
        try {
          const response = await Roller.ExecuteRoll(req);
          receive({
            id: nextId.current++,
            at: new Date(),
            notation: notation(req),
            label: label || undefined,
            player: "You",
            for: player,
            only: "private",
            ref: id,
            canReveal: true,
            request: req,
            response,
          });
        } catch (e) {
          setError(`Couldn't make ${player}'s blind roll: ${errText(e)}`);
        }
      }),
      Events.On(SessionRevealed, (ev) => {
        updateEntries((e) => (e.ref === ev.data ? { ...e, only: undefined, canReveal: false, revealed: true } : e));
      }),
    ];
    return () => offs.forEach((off) => off());
  }, []);

  useEffect(() => {
    if (myTurn) haptic();
  }, [myTurn]);

  useEffect(() => {
    if (!toast) return;
    const id = setTimeout(() => setToast(null), 3500);
    return () => clearTimeout(id);
  }, [toast]);

  const showTab = (t: Tab) => {
    setTab(t);
    if (t === "history") {
      setUnseen(0);
      setToast(null);
    }
  };

  const selectEntry = useCallback((e: HistoryEntry) => {
    setCurrent(e);
    setTab("roll");
  }, []);
  const clearHistory = useCallback(() => {
    setHistory([]);
    setCurrent(null);
  }, []);

  const reveal = useCallback((e: HistoryEntry) => {
    if (!e.ref || rollingRef.current) return;
    // From now on, everyone needs to see changes to this roll.
    updateEntries((x) => (x.id === e.id ? { ...x, shared: true } : x));
    Session.RevealRoll(e.ref, e.for ?? "", toShare(e)).catch((err) => {
      updateEntries((x) => (x.id === e.id ? { ...x, shared: false } : x));
      setError(`Couldn't reveal that roll: ${errText(err)}`);
    });
  }, []);

  const addPast = (past: RollEvent[], selfId?: string) => {
    const entries = past.map((ev) => remoteEntry(nextId.current++, ev, selfId)).reverse();
    setHistory((h) => addToHistory(h, ...entries));
    setCurrent((e) => e && newerVersion(e, entries));
  };
  const onJoined = ({ state, history }: JoinResult) => addPast(history ?? [], state.selfId);

  const roll = useCallback(
    async ({ request: req = request ?? undefined, label, to: asked, damage, share }: RollOptions = {}): Promise<boolean> => {
      if (!req || rollingRef.current) return false;
      // Set when ROLL is pressed, even if the DM changes mid-roll.
      const to = asked ?? rollTo;
      const dmId = sessionState.dmId;
      if (!options.includes(to)) {
        setNotice("");
        setError(asked ? `You can't make a "${ROLL_TO[to].label}" roll right now` : "Choose who sees your rolls first");
        return false;
      }
      const as = (dm && npc.trim()) || undefined;
      rollingRef.current = true;
      haptic();
      setTab("roll");
      mainRef.current?.scrollTo({ top: 0, behavior: "smooth" });
      setRolling(true);
      setError(null);
      setNotice("");
      try {
        if (to === Audience.AudienceBlind) {
          await Promise.all([Session.BlindRoll(label ?? "", req, dmId), sleep(380)]);
          setCurrent(null);
          setNotice("Blind roll sent. Only the DM sees the result.");
          return true;
        }
        const [res] = await Promise.all([Roller.ExecuteRoll(req), sleep(380)]);
        const entry: HistoryEntry = {
          id: nextId.current++,
          at: new Date(),
          notation: notation(req),
          label,
          player: inSession ? "You" : undefined,
          dm,
          as,
          only: to === Audience.AudienceEveryone ? undefined : to,
          ref: newId("r"),
          canReveal: to === "private",
          shared: inSession && to !== "private",
          damage,
          request: req,
          response: res,
        };
        setCurrent(entry);
        setHistory((h) => addToHistory(h, entry));
        if (entry.shared && to !== "private") {
          const shared = toShare(entry);
          (share ? share(shared) : Session.ShareRoll(shared, to, dmId)).catch((e) => setError(`Couldn't share that roll: ${errText(e)}`));
        }
        return true;
      } catch (e) {
        setError(errText(e));
        return false;
      } finally {
        rollingRef.current = false;
        setRolling(false);
      }
    },
    [request, rollTo, sessionState, npc],
  );

  const changeRoll = useCallback(async (entry: HistoryEntry, change: RollChange) => {
    if (rollingRef.current) return;
    rollingRef.current = true;
    try {
      const changed = await Roller.ChangeRoll({ request: entry.request, response: entry.response }, change);
      haptic();
      setError(null);
      setRolling(true);
      await sleep(380);
      const next: HistoryEntry = { ...entry, ...changed, notation: notation(changed.request) };
      updateEntries((e) => (e.id === entry.id ? { ...e, ...changed, notation: next.notation } : e));
      if (entry.shared) Session.ChangeRoll(toShare(next)).catch((e) => setError(`Couldn't share that change: ${errText(e)}`));
    } finally {
      rollingRef.current = false;
      setRolling(false);
    }
  }, []);

  const changeCombat = (change: CombatChange) => {
    setError(null);
    Session.ChangeCombat({ ...change, combat: combat?.id }).catch((e) => setError(errText(e)));
  };

  const initiativeKey = combat && me ? `${combat.id}/${me.try}` : "";
  const rollInitiative = async (req: RollRequest) => {
    if (!combat || !me) return;
    const { id } = combat;
    const { try: attempt } = me;
    setSentInitiative(initiativeKey);
    const rolled = await roll({
      request: req,
      label: "Initiative",
      to: Audience.AudienceEveryone,
      share: (r) =>
        Session.RollInitiative(id, attempt, r).catch((e) => {
          setSentInitiative("");
          throw e;
        }),
    });
    if (!rolled) setSentInitiative("");
  };

  const addFighters = async ({ name, count, initiative, together, hidden }: NewFighters): Promise<boolean> => {
    if (!combat) return false;
    setError(null);
    try {
      const names = combatantNames((combat.order ?? []).map((c) => c.name), name, count);
      let add: NewCombatant[];
      if (typeof initiative === "number") {
        add = names.map((n) => ({ name: n, initiative, bonus: 0, hidden }));
      } else {
        const rolls = await Promise.all(Array.from({ length: together ? 1 : count }, () => Roller.ExecuteRoll(initiative)));
        const entries = rolls.map((response, i): HistoryEntry => ({
          id: nextId.current++,
          at: new Date(),
          notation: notation(initiative),
          label: "Initiative",
          player: "You",
          dm: true,
          as: together ? name.trim() : names[i],
          only: "private",
          ref: newId("r"),
          canReveal: true,
          request: initiative,
          response,
        }));
        setHistory((h) => addToHistory(h, ...entries));
        add = names.map((n, i) => ({ name: n, initiative: rolls[together ? 0 : i].total, bonus: initiative.modifier, hidden }));
      }
      await Session.ChangeCombat({ op: CombatOp.CombatAdd, combat: combat.id, add });
      return true;
    } catch (e) {
      setError(errText(e));
      return false;
    }
  };

  const rollDamage = useCallback(
    ({ name, request: req }: Damage, crit: boolean) => {
      const damage = damageRequest(req);
      void roll({ request: crit ? critical(damage) : damage, label: `${name} ${crit ? "critical" : "damage"}` });
    },
    [roll],
  );

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.code !== "Space" || e.repeat || modalOpen()) return;
      const t = e.target as HTMLElement | null;
      if (t && (t.tagName === "INPUT" || t.tagName === "TEXTAREA" || t.isContentEditable)) return;
      e.preventDefault();
      if (t && t.tagName === "BUTTON") t.blur();
      roll();
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [roll]);

  const setPool = (next: DieGroup[]) => {
    setPoolOnly(next);
    if (!next.some(canHaveAdvantage)) setMode("normal");
  };

  const canAdd = (dice: number) => {
    if (poolSize + dice <= MAX_DICE_PER_ROLL) return true;
    setError(`At most ${MAX_DICE_PER_ROLL} dice per roll`);
    return false;
  };

  const changeCount = (index: number, delta: number) => {
    if (delta > 0 && !canAdd(pool[index].twice ? 2 * delta : delta)) return;
    setPool(
      pool
        .map((g, i) => {
          if (i !== index) return g;
          const n = g.count + delta;
          return { ...g, count: n, keepCount: g.keepCount && Math.min(g.keepCount, n) };
        })
        .filter((g) => g.count > 0),
    );
  };

  const addDie = (sides: number) => {
    if (!canAdd(1)) return;
    const i = pool.findIndex((g) => g.sides === sides && !g.keep && !g.subtract && !g.min && !g.twice);
    if (i >= 0) changeCount(i, 1);
    else setPool([...pool, { count: 1, sides }]);
  };

  const rollTyped = (typed: ParsedRoll) => {
    setPool(typed.pool);
    setModifier(typed.modifier);
    setFloor(typed.floor);
    setMode("normal");
    void roll({ request: buildRequest(typed.pool, typed.modifier, "normal", typed.floor) ?? undefined });
  };
  const addCustom = () => {
    const n = Math.floor(Number(customSides));
    if (!Number.isFinite(n) || n < 2 || n > MAX_SIDES) {
      setError(`Custom dice need between 2 and ${MAX_SIDES.toLocaleString()} sides`);
      return;
    }
    addDie(n);
    setCustomSides("");
  };

  const changeModifier = (n: number) => setModifier(clampModifier(n));

  const chooseMode = (m: Mode) => {
    if (m !== "normal" && !pool.some(canHaveAdvantage)) {
      if (!canAdd(1)) return;
      setPoolOnly([{ count: 1, sides: 20 }, ...pool]);
    }
    setMode(m);
  };

  const savePreset = (saved: Omit<Preset, "id">, id?: string) =>
    setPresets((ps) => (id ? ps.map((p) => (p.id === id ? { ...saved, id } : p)) : [...ps, { ...saved, id: newId("p") }]));

  const removePreset = (id: string) => setPresets((ps) => ps.filter((p) => p.id !== id));

  const promotePreset = (id: string) =>
    setPresets((ps) => {
      const p = ps.find((x) => x.id === id);
      return p ? [p, ...ps.filter((x) => x.id !== id)] : ps;
    });

  const rollControls = (
    <RollControls
      options={options}
      value={rollTo}
      onChange={(to) => {
        chooseRollTo(to);
        setError(null);
      }}
      dm={
        dm
          ? {
              npc,
              onNpc: setNpc,
              onAsk: () => setAsking(true),
              onCombat: combat ? undefined : () => changeCombat({ op: CombatOp.CombatStart }),
            }
          : undefined
      }
    />
  );

  return (
    <div className="flex h-full flex-col bg-ink text-chalk">
      <header className="flex items-center justify-between border-b border-edge px-4 py-3 md:px-6">
        <div className="flex items-baseline gap-3">
          <span className="font-mono text-2xl font-bold tracking-tight text-brass">arii</span>
          <span className="hidden text-sm text-dust italic md:inline">Actually, Random Is Impossible.</span>
        </div>
        <div className="flex items-center gap-3">
          <SessionPanel state={sessionState} onJoined={onJoined} />
          <kbd className="hidden rounded border border-edge px-2 py-0.5 font-mono text-xs text-dust md:inline">Space to roll</kbd>
        </div>
      </header>

      {combat && me && (
        <CombatBanner
          combat={combat}
          me={me}
          sent={sentInitiative === initiativeKey}
          rolling={rolling}
          reconnecting={sessionState.reconnecting}
          onRoll={rollInitiative}
          onEndTurn={() => changeCombat({ op: CombatOp.CombatNext, id: me.id, round: combat.round })}
        />
      )}
      <AskPrompts asks={asks} rolling={rolling} onRoll={(request, label, to) => roll({ request, label, to })} onDone={(id) => setAsks((a) => a.filter((x) => x.id !== id))} />
      {asking && dm && <AskForm state={sessionState} request={request} onClose={() => setAsking(false)} />}

      <div className="flex min-h-0 flex-1 flex-col md:flex-row">
        <main
          ref={mainRef}
          className={`${tab === "roll" ? "flex" : "hidden"} min-h-0 min-w-0 flex-1 flex-col overflow-y-auto overscroll-contain md:flex`}
        >
          <section className="space-y-3 border-b border-edge px-4 py-4 md:space-y-4 md:px-6 md:py-5">
            <div className="grid grid-cols-4 gap-2 md:flex md:flex-wrap md:items-center">
              {STANDARD_DICE.map((s) => (
                <button
                  key={s}
                  onClick={() => addDie(s)}
                  className="group flex flex-col items-center gap-0.5 rounded-lg border border-edge bg-panel py-1.5 transition hover:-translate-y-0.5 hover:border-brass/60 active:translate-y-0 active:border-brass/60 md:w-[4.5rem] md:gap-1 md:py-2"
                  title={`Add a d${s}`}
                >
                  <DieShape sides={s} className="h-6 w-6 text-dust transition group-hover:text-brass md:h-8 md:w-8" />
                  <span className="font-mono text-xs font-semibold">d{s}</span>
                </button>
              ))}
              <div className="flex flex-col overflow-hidden rounded-lg border border-edge bg-panel md:ml-2 md:flex-row md:items-center">
                <div className="flex flex-1 items-center justify-center md:flex-none">
                  <span className="pl-2 font-mono text-sm text-dust md:pl-3">d</span>
                  <input
                    type="number"
                    inputMode="numeric"
                    min={2}
                    value={customSides}
                    onChange={(e) => setCustomSides(e.target.value)}
                    onKeyDown={(e) => e.key === "Enter" && addCustom()}
                    placeholder="N"
                    className="w-full min-w-0 bg-transparent px-1 py-2 font-mono text-sm outline-none placeholder:text-dust/50 md:w-16 md:py-3"
                    aria-label="Custom die sides"
                  />
                </div>
                <button
                  onClick={addCustom}
                  className="border-t border-edge py-1.5 text-xs text-dust hover:bg-edge hover:text-chalk active:bg-edge md:h-full md:border-t-0 md:border-l md:px-3 md:py-3 md:text-sm"
                >
                  Add
                </button>
              </div>
            </div>

            <PoolEditor pool={pool} mode={mode} onChange={setPool} onCount={changeCount} />

            <div className="flex flex-wrap items-center gap-x-4 gap-y-3 md:gap-x-6">
              <div className="flex items-center gap-2">
                <span className="text-xs font-semibold tracking-wider text-dust uppercase md:tracking-widest">
                  Mod<span className="hidden md:inline">ifier</span>
                </span>
                <div className="flex items-center overflow-hidden rounded-lg border border-edge bg-panel">
                  <button onClick={() => changeModifier(modifier - 1)} className="px-3 py-2 text-lg leading-none hover:bg-edge active:bg-edge md:py-1.5" aria-label="Decrease modifier">
                    −
                  </button>
                  <input
                    type="number"
                    inputMode="numeric"
                    value={modifier}
                    onChange={(e) => changeModifier(Number(e.target.value))}
                    className="w-10 bg-transparent text-center font-mono outline-none md:w-14"
                    aria-label="Modifier"
                  />
                  <button onClick={() => changeModifier(modifier + 1)} className="px-3 py-2 text-lg leading-none hover:bg-edge active:bg-edge md:py-1.5" aria-label="Increase modifier">
                    +
                  </button>
                </div>
                {floor === undefined ? (
                  <button
                    onClick={() => setFloor(1)}
                    title="Set the lowest total this roll can have, like for Indomitable Might"
                    className="text-xs text-dust underline decoration-dust/40 underline-offset-2 hover:text-chalk"
                  >
                    Min total
                  </button>
                ) : (
                  <label className="flex items-center gap-1.5 text-xs text-dust">
                    Min total
                    <input
                      type="number"
                      inputMode="numeric"
                      min={0}
                      value={floor}
                      onChange={(e) => setFloor(Math.min(MAX_MODIFIER, Math.max(0, Math.trunc(Number(e.target.value)) || 0)))}
                      className="w-14 rounded-lg border border-edge bg-panel py-1.5 text-center font-mono text-sm text-chalk outline-none focus:border-brass/60"
                    />
                    <button onClick={() => setFloor(undefined)} aria-label="Remove the minimum total" className="px-1 py-1.5 hover:text-chalk">
                      ×
                    </button>
                  </label>
                )}
              </div>

              <div className="flex w-full gap-1.5 rounded-full border border-edge bg-panel p-1 md:w-auto md:flex-wrap">
                {MODES.map((m) => (
                  <button
                    key={m.id}
                    onClick={() => chooseMode(m.id)}
                    title={m.hint}
                    className={`flex-1 rounded-full px-3.5 py-2 text-sm font-medium transition md:flex-none md:py-1.5 ${
                      mode === m.id ? "bg-brass text-ink shadow-[0_0_16px_rgba(233,180,76,0.35)]" : "text-dust hover:text-chalk"
                    }`}
                  >
                    {m.label}
                  </button>
                ))}
              </div>

              <TypedRoll onRoll={rollTyped} />
            </div>

            <PresetBar
              presets={presets}
              request={request}
              rolling={rolling}
              onRoll={(p) => roll({ request: p.request, label: p.name, damage: p.damage && { name: p.name, request: p.damage, critAt: p.critAt } })}
              onPromote={promotePreset}
              onSave={savePreset}
              onRemove={removePreset}
            />
          </section>

          <section className="tray-surface relative order-first flex min-h-[15rem] shrink-0 flex-col items-center justify-center gap-6 border-b border-edge px-4 pt-11 pb-4 md:order-none md:min-h-80 md:flex-1 md:shrink md:flex-row md:overflow-hidden md:border-b-0 md:px-6 md:py-0">
            <div className="absolute top-3 flex items-center gap-3 text-[11px] whitespace-nowrap md:hidden">
              <StatusPill desktop={hasBackend()} />
              <AboutButton />
            </div>
            <div className="flex w-full flex-col items-center justify-center-safe md:h-full md:min-w-0 md:flex-1 md:overflow-y-auto md:py-3">
              <ResultStage
                entry={current}
                rolling={rolling}
                notice={notice}
                onReveal={dm ? reveal : undefined}
                onChange={current && canChange(current, history) ? changeRoll : undefined}
                onDamage={rollDamage}
              />
            </div>

            <div className="hidden h-full w-64 shrink-0 flex-col items-center justify-center-safe gap-3 overflow-y-auto py-3 md:flex">
              {rollControls}
              <button
                onClick={() => roll()}
                disabled={!request || rolling}
                className="rounded-2xl bg-gradient-to-b from-brass to-brass-deep px-12 py-4 font-mono text-2xl font-black tracking-[0.3em] text-ink shadow-[0_6px_0_#7a5718,0_10px_30px_rgba(233,180,76,0.25)] transition hover:brightness-110 active:translate-y-1 active:shadow-[0_2px_0_#7a5718] disabled:cursor-not-allowed disabled:opacity-40"
              >
                ROLL
              </button>
              <span className="max-w-full text-center font-mono text-sm break-words text-dust">{request ? notation(request) : "Add dice to roll"}</span>
              {error && <span className="text-center text-sm text-fumble">{error}</span>}
            </div>
          </section>
        </main>

        <div className="contents md:flex md:min-h-0 md:w-80 md:shrink-0 md:flex-col md:border-l md:border-edge">
        {combat && (
          <CombatPanel state={sessionState} combat={combat} onChange={changeCombat} onAdd={addFighters} hiddenOnPhone={tab !== "combat"} />
        )}
        <HistoryPanel
          entries={history}
          selectedId={current?.id}
          hiddenOnPhone={tab !== "history"}
          onSelect={selectEntry}
          onClear={clearHistory}
          onReveal={dm ? reveal : undefined}
        />
        </div>
      </div>

      <div className="relative border-t border-edge bg-ink md:hidden">
        {toast && tab === "roll" && (
          <button
            onClick={() => showTab("history")}
            className="animate-pop absolute right-4 bottom-full left-4 mb-2 flex items-center justify-between gap-3 rounded-xl border border-luck/40 bg-panel px-4 py-2.5 text-left shadow-[0_8px_24px_rgba(0,0,0,0.5)]"
          >
            <span className="min-w-0 flex-1 truncate text-sm">
              <span className="font-semibold text-luck">{rollerName(toast)}</span> {toast.updated ? "changed" : "rolled"}{" "}
              <span className="font-mono text-dust">{toast.label ?? toast.notation}</span>
            </span>
            <RollBadges entry={toast} />
            <span className="font-mono text-xl font-black tabular-nums">{toast.response.total}</span>
          </button>
        )}
        <div className="space-y-2 px-4 pt-3 pb-2">
          {rollControls}
          {error && <p className="text-center text-sm text-fumble">{error}</p>}
          <button
            onClick={() => roll()}
            disabled={!request || rolling}
            className="flex w-full flex-col items-center rounded-2xl bg-gradient-to-b from-brass to-brass-deep py-3 text-ink shadow-[0_5px_0_#7a5718] transition active:translate-y-1 active:shadow-[0_1px_0_#7a5718] disabled:opacity-40"
          >
            <span className="font-mono text-2xl leading-tight font-black tracking-[0.3em]">ROLL</span>
            <span className="font-mono text-xs font-semibold opacity-70">{request ? notation(request) : "Add dice to roll"}</span>
          </button>
        </div>
        <nav className={`grid text-sm font-semibold ${combat ? "grid-cols-3" : "grid-cols-2"}`}>
          {((combat ? ["roll", "combat", "history"] : ["roll", "history"]) as Tab[]).map((t) => (
            <button
              key={t}
              onClick={() => showTab(t)}
              className={`flex items-center justify-center gap-2 py-3 tracking-widest uppercase transition ${
                tab === t ? "text-brass" : "text-dust"
              }`}
            >
              {TAB_NAMES[t]}
              {t === "history" && unseen > 0 && (
                <span className="rounded-full bg-luck px-1.5 py-0.5 font-mono text-[10px] leading-none text-ink">{unseen}</span>
              )}
            </button>
          ))}
        </nav>
      </div>

      <footer className="hidden items-center justify-between border-t border-edge px-4 py-2 text-xs text-dust md:flex md:px-6">
        <StatusPill desktop={hasBackend()} />
        <span className="hidden md:inline">Every roll: OS CSPRNG ⊕ drand beacon → SHA-256 → Lemire unbiased sampling</span>
        <AboutButton />
      </footer>
    </div>
  );
}
