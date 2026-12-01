import { KeepMode, type DieGroup, type DieResult, type RollRequest } from "./api";
import { MAX_DICE_PER_ROLL, MAX_MODIFIER, MAX_SIDES } from "./limits";

export type Mode = "normal" | "advantage" | "disadvantage";

export interface ParsedRoll {
  pool: DieGroup[];
  modifier: number;
  floor?: number;
}

export const rollsOf = (g: DieGroup): number => (g.twice ? g.count * 2 : g.count);

export const canHaveAdvantage = (g: DieGroup): boolean => g.sides === 20 && !g.keep && !g.subtract && !g.twice;

function withAdvantage(pool: DieGroup[], mode: Mode): DieGroup[] {
  if (mode === "normal") return pool;
  const keep = mode === "advantage" ? KeepMode.KeepHighest : KeepMode.KeepLowest;
  return pool.flatMap((g) =>
    canHaveAdvantage(g) ? Array.from({ length: g.count }, () => ({ ...g, count: 2, keep, keepCount: 1 })) : [g],
  );
}

export function buildRequest(pool: DieGroup[], modifier: number, mode: Mode, floor?: number): RollRequest | null {
  if (pool.length === 0) return null;
  const request: RollRequest = { dice: withAdvantage(pool, mode), modifier, keepMode: KeepMode.KeepAll, keepCount: 1 };
  return floor === undefined ? request : { ...request, floor };
}

// Old presets put a single group's keep rule on the whole roll. Nothing can be added to those.
export function moveKeepRule(r: RollRequest): RollRequest {
  const only = r.dice?.length === 1 ? r.dice[0] : undefined;
  if (!only || r.keepMode === KeepMode.KeepAll) return r;
  return { ...r, dice: [{ ...only, keep: r.keepMode, keepCount: r.keepCount }], keepMode: KeepMode.KeepAll, keepCount: 1 };
}

export function critical(damage: RollRequest): RollRequest {
  return {
    ...damage,
    dice: (damage.dice ?? []).map((g) => (g.subtract ? g : { ...g, count: g.count * 2, keepCount: g.keepCount && g.keepCount * 2 })),
    keepCount: damage.keepMode === KeepMode.KeepAll ? damage.keepCount : damage.keepCount * 2,
  };
}

// Damage can be 0, but it can't be negative.
export function damageRequest(r: RollRequest): RollRequest {
  const canBeNegative = r.modifier < 0 || r.dice?.some((g) => g.subtract);
  return canBeNegative && r.floor == null ? { ...r, floor: 0 } : r;
}

export interface AskOptions {
  bonus: string;
  mode: Mode;
  reliable: boolean;
}

export function askRequest(asked: RollRequest, { bonus, mode, reliable }: AskOptions): RollRequest {
  const r = moveKeepRule(asked);
  const extra = bonus.trim() ? parseBonus(bonus) : { pool: [], modifier: 0, floor: undefined };
  const dice = (r.dice ?? []).map((g) => (reliable && g.sides === 20 && !g.subtract ? { ...g, min: Math.max(g.min ?? 0, 10) } : g));
  const request = { ...r, dice: [...withAdvantage(dice, mode), ...extra.pool], modifier: extra.modifier };
  return extra.floor === undefined ? request : { ...request, floor: extra.floor };
}

export const counted = (d: DieResult): number => Math.max(d.value, d.min ?? 0);

const FLOOR = /min(\d+)$/;
const TERM = /([+-]?)(?:(\d*)d(\d+|%)(?:(kh|kl|dh|dl|k)(\d*)|(adv|dis))?(?:mi(\d+))?(twice)?|(\d+))/y;

export function parseRoll(text: string): ParsedRoll {
  const parsed = parseBonus(text);
  if (parsed.pool.length === 0) throw new Error("Type some dice, like 1d20 + 5");
  return parsed;
}

export function parseBonus(text: string): ParsedRoll {
  const s = text.toLowerCase().replace(/[−–—]/g, "-");
  if (/\d\s+\d/.test(s)) throw new Error("Put + or − between each part of the roll");
  const all = s.replace(/\s+/g, "");
  const floorText = all.match(FLOOR)?.[1];
  const floor = floorText === undefined ? undefined : Number(floorText);
  if (floor !== undefined && floor > MAX_MODIFIER) throw new Error(`The minimum total can't be more than ${MAX_MODIFIER.toLocaleString()}`);
  const src = all.replace(FLOOR, "");
  if (!src) throw new Error("Type a bonus, like 5 or 1d4 + 5");
  const pool: DieGroup[] = [];
  let modifier = 0;
  let total = 0;

  TERM.lastIndex = 0;
  for (let at = 0; at < src.length; at = TERM.lastIndex) {
    const m = TERM.exec(src);
    if (!m) throw new Error(`Can't read "${src.slice(at, at + 12)}". Try something like 2d20kh1 + 1d4 + 5`);
    const [, sign, count, sides, rule, ruleCount, adv, min, twice, flat] = m;
    if (at > 0 && !sign) throw new Error("Put + or − between each part of the roll");
    const subtract = sign === "-";

    if (flat !== undefined) {
      modifier += subtract ? -Number(flat) : Number(flat);
      continue;
    }
    const g: DieGroup = { count: count ? Number(count) : 1, sides: sides === "%" ? 100 : Number(sides) };
    if (g.sides < 2 || g.sides > MAX_SIDES) throw new Error(`Dice need between 2 and ${MAX_SIDES.toLocaleString()} sides`);
    if (g.count < 1) throw new Error("Each kind of die needs a count of at least 1");
    total += adv || twice ? g.count * 2 : g.count;
    if (total > MAX_DICE_PER_ROLL) throw new Error(`At most ${MAX_DICE_PER_ROLL} dice per roll`);

    if (min) {
      g.min = Number(min);
      if (g.min < 1 || g.min > g.sides) throw new Error(`A d${g.sides}'s lowest value must be between 1 and ${g.sides}`);
    }
    if (twice) {
      if (rule || adv) throw new Error("Dice that are rolled twice can't also have a keep rule");
      g.twice = true;
    }
    if (adv) {
      if (g.sides !== 20 || subtract) throw new Error("adv and dis only work on d20s you're adding");
      pool.push(...withAdvantage([g], adv === "adv" ? "advantage" : "disadvantage"));
      continue;
    }
    if (rule) {
      const n = ruleCount ? Number(ruleCount) : 1;
      const keep = rule.startsWith("d") ? g.count - n : n;
      if (n < 1 || keep < 1 || keep > g.count) throw new Error(`Can't keep ${Math.max(keep, 0)} of ${g.count}d${g.sides}`);
      g.keep = rule === "kl" || rule === "dh" ? KeepMode.KeepLowest : KeepMode.KeepHighest;
      g.keepCount = keep;
    }
    if (subtract) g.subtract = true;
    pool.push(g);
  }
  if (Math.abs(modifier) > MAX_MODIFIER) throw new Error(`The modifier must be within ±${MAX_MODIFIER.toLocaleString()}`);
  return { pool, modifier, floor };
}
