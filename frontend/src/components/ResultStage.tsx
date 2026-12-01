import { memo, useEffect, useRef, useState } from "react";
import type { DieResult, RollChange } from "../api";
import { ChangePanel } from "./ChangePanel";
import { DieShape } from "./DieShape";
import { counted, critical } from "../dice";
import { notation as rollNotation } from "../notation";
import { dieValues, isAdded, naturalD20, plainTotal, rollerName, type Damage, type HistoryEntry } from "../rolls";
import { RevealButton, RollBadges } from "./RollBadges";

export function faceTone(d: DieResult): "crit" | "fumble" | "plain" {
  if (d.subtract) return "plain";
  if (counted(d) === d.sides) return "crit";
  if (counted(d) === 1) return "fumble";
  return "plain";
}

const TONE: Record<string, string> = {
  crit: "text-crit drop-shadow-[0_0_14px_rgba(245,197,66,0.55)]",
  fumble: "text-fumble drop-shadow-[0_0_12px_rgba(240,82,82,0.45)]",
  plain: "text-chalk/80",
};

interface DieCardProps {
  die: DieResult;
  index: number;
  added: boolean;
  picked: boolean;
  onPick?: () => void;
}

function DieCard({ die, index, added, picked, onPick }: DieCardProps) {
  const tone = faceTone(die);
  const values = dieValues(die);
  const value = `${die.subtract ? "−" : ""}${counted(die)}`;
  const big = value.length > 3;
  const details = [die.dropped && "dropped", die.set && "chosen", added && "added"].filter(Boolean).join(", ");
  const name = `d${die.sides}: ${values.join(" then ")}${details && ` (${details})`}`;
  const Tag = onPick ? "button" : "div";
  return (
    <Tag
      onClick={onPick}
      aria-pressed={onPick && picked}
      aria-label={onPick && name}
      className={`animate-tumble relative flex flex-col items-center rounded-lg p-1 ${picked ? "bg-brass/15 ring-2 ring-brass" : die.dropped ? "opacity-35 grayscale" : ""} ${
        onPick ? "cursor-pointer outline-1 outline-brass/60 outline-dashed hover:bg-brass/10" : ""
      }`}
      style={{ animationDelay: `${Math.min(index, 24) * 35}ms` }}
      title={name}
    >
      <div className={`relative h-14 w-14 md:h-20 md:w-20 ${TONE[tone]}`}>
        <DieShape sides={die.sides} className="absolute inset-0 h-full w-full" />
        <span
          className={`absolute inset-0 flex items-center justify-center font-mono font-black ${big ? "text-sm md:text-lg" : "text-xl md:text-2xl"} ${
            die.dropped ? "line-through decoration-2" : ""
          } ${tone === "plain" ? "text-chalk" : ""}`}
          style={die.sides === 4 ? { paddingTop: "18%" } : undefined}
        >
          {value}
        </span>
      </div>
      <span className="mt-1 font-mono text-[10px] tracking-wider text-dust uppercase">
        {added && "added "}d{die.sides}
        {die.dropped && <span className="hidden md:inline"> · dropped</span>}
      </span>
      {values.length > 1 && (
        <span className="font-mono text-[11px] text-luck">
          <s className="text-dust">{values.slice(0, -1).join(" ")}</s> → {values[values.length - 1]}
        </span>
      )}
      {die.set && <span className="text-[10px] text-luck">chosen</span>}
    </Tag>
  );
}

interface Props {
  entry: HistoryEntry | null;
  rolling: boolean;
  notice: string;
  onReveal?: (e: HistoryEntry) => void;
  onChange?: (e: HistoryEntry, change: RollChange) => Promise<void>;
  onDamage: (damage: Damage, crit: boolean) => void;
}

export const ResultStage = memo(function ResultStage({ entry, rolling, notice, ...actions }: Props) {
  if (rolling) {
    return (
      <div className="flex h-40 items-center justify-center gap-4 md:h-56">
        {[20, 12, 6].map((s, i) => (
          <div key={s} className="animate-shake" style={{ animationDelay: `${i * 60}ms` }}>
            <DieShape sides={s} className="h-16 w-16 text-brass/70" strokeWidth={5} />
          </div>
        ))}
      </div>
    );
  }

  if (!entry) {
    return (
      <div className="flex h-40 flex-col items-center justify-center gap-3 text-dust md:h-56">
        <DieShape sides={20} className="h-14 w-14 text-edge md:h-20 md:w-20" />
        <p className="text-sm">
          {notice || (
            <>
              Build a pool, then hit ROLL<span className="hidden md:inline"> or press Space</span>.
            </>
          )}
        </p>
      </div>
    );
  }

  return <Result key={entry.id} entry={entry} {...actions} />;
});

function Result({ entry, onReveal, onChange, onDamage }: Pick<Props, "onReveal" | "onChange" | "onDamage"> & { entry: HistoryEntry }) {
  // null means you're not changing the roll.
  const [picked, setPicked] = useState<number[] | null>(null);
  const { request, response, notation, label, remote, as, for: forPlayer } = entry;
  const dice = response.dice ?? [];
  const natural = naturalD20(response);
  const total = plainTotal(response);
  const crit = natural !== undefined && natural >= (entry.damage?.critAt ?? 20);
  const callout =
    natural === 20 ? "NATURAL 20" : natural === 1 ? "NATURAL 1" : crit ? `CRITICAL HIT ON ${natural}` : null;
  const changing = onChange ? picked : null;
  const ref = useRef<HTMLDivElement>(null);
  const open = changing !== null;

  useEffect(() => {
    if (open) ref.current?.scrollIntoView({ block: "nearest" });
  }, [open]);

  const pick = (i: number) => setPicked((p) => (p?.includes(i) ? p.filter((x) => x !== i) : [...(p ?? []), i]));

  return (
    <div ref={ref} className="flex w-full max-w-4xl flex-col items-center gap-3">
      <div className="flex max-h-44 flex-wrap justify-center gap-3 overflow-y-auto p-2 md:max-h-72">
        {dice.map((d, i) => (
          <DieCard
            key={i}
            die={d}
            index={i}
            added={isAdded(request, dice, i)}
            picked={changing?.includes(i) ?? false}
            onPick={changing ? () => pick(i) : undefined}
          />
        ))}
      </div>
      {/* Hide the total while changing a roll, so the dice and buttons fit together. */}
      <div className={`animate-pop flex flex-col items-center md:pt-2 ${changing ? "hidden" : ""}`} style={{ animationDelay: "200ms" }}>
        {callout && (
          <span
            className={`mb-1 rounded-full px-3 py-0.5 font-mono text-xs font-bold tracking-[0.25em] ${
              crit ? "bg-luck/15 text-luck" : "bg-fumble/15 text-fumble"
            }`}
          >
            {callout}
          </span>
        )}
        <span className="font-mono text-6xl leading-none font-black tabular-nums md:text-7xl">{response.total}</span>
        <span className="mt-2 font-mono text-xs text-dust">
          {(remote || as || forPlayer) && <span className="font-sans font-semibold text-luck">{rollerName(entry)} · </span>}
          {label && <span className="font-sans font-medium text-brass">{label} · </span>}
          {notation}
          {response.modifier !== 0 && (
            <>
              {" "}
              · dice {total - response.modifier}, modifier {signed(response.modifier)}
              {request.addedModifier ? ` (${signed(request.addedModifier)} added later)` : ""}
            </>
          )}
          {total < response.total && <> · raised from {total}</>}
        </span>
        <div className="mt-2 flex flex-wrap items-center justify-center gap-1.5 empty:hidden">
          <RollBadges entry={entry} />
          <RevealButton entry={entry} onReveal={onReveal} />
        </div>
        {entry.damage && <DamageButtons damage={entry.damage} crit={crit} onDamage={onDamage} />}
        {onChange && (
          <button
            onClick={() => setPicked(dice.length === 1 && !dice[0].set ? [0] : [])}
            title="Reroll dice, or add to the roll"
            className="mt-3 rounded-lg border border-edge px-3 py-1.5 text-sm text-dust hover:border-brass/60 hover:text-chalk"
          >
            Reroll or add
          </button>
        )}
      </div>
      {changing && onChange && (
        <ChangePanel dice={dice} picked={changing} onChange={(change) => onChange(entry, change)} onClose={() => setPicked(null)} />
      )}
    </div>
  );
}

const signed = (n: number): string => (n > 0 ? `+${n}` : `${n}`);

function DamageButtons({ damage, crit, onDamage }: { damage: Damage; crit: boolean; onDamage: Props["onDamage"] }) {
  return (
    <div className="mt-3 flex flex-wrap justify-center gap-2">
      {[false, true].map((c) => {
        const req = c ? critical(damage.request) : damage.request;
        return (
          <button
            key={String(c)}
            onClick={() => onDamage(damage, c)}
            className={`rounded-lg border px-3 py-1.5 text-sm font-semibold ${
              c === crit ? "border-brass bg-brass text-ink" : "border-edge text-dust hover:border-brass/60 hover:text-chalk"
            }`}
          >
            {c ? "Critical" : "Damage"} <span className="font-mono text-xs font-normal">{rollNotation(req)}</span>
          </button>
        );
      })}
    </div>
  );
}
