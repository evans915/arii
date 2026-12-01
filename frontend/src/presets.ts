import { KeepMode, type DieGroup, type RollRequest } from "./api";
import { moveKeepRule, rollsOf } from "./dice";
import { MAX_DICE_PER_ROLL, MAX_MODIFIER, MAX_SIDES } from "./limits";

export interface Preset {
  id: string;
  name: string;
  request: RollRequest;
  damage?: RollRequest;
  critAt?: number;
}

const STORAGE_KEY = "arii.presets.v1";
const KEEP_MODES: KeepMode[] = [KeepMode.KeepAll, KeepMode.KeepHighest, KeepMode.KeepLowest];

export const DEFAULT_PRESETS: Preset[] = [
  {
    id: "builtin-ability-score",
    name: "Ability score",
    request: { dice: [{ count: 4, sides: 6, keep: KeepMode.KeepHighest, keepCount: 3 }], modifier: 0, keepMode: KeepMode.KeepAll, keepCount: 1 },
  },
];

const isInt = (v: unknown, min: number, max: number): v is number =>
  typeof v === "number" && Number.isInteger(v) && v >= min && v <= max;

function isGroup(g: any): g is DieGroup {
  return (
    g &&
    isInt(g.count, 1, MAX_DICE_PER_ROLL) &&
    isInt(g.sides, 2, MAX_SIDES) &&
    (g.keep === undefined
      ? g.keepCount === undefined
      : (g.keep === KeepMode.KeepHighest || g.keep === KeepMode.KeepLowest) && isInt(g.keepCount, 1, g.count)) &&
    (g.min === undefined || isInt(g.min, 1, g.sides)) &&
    (g.twice === undefined || (typeof g.twice === "boolean" && !(g.twice && g.keep))) &&
    (g.subtract === undefined || typeof g.subtract === "boolean")
  );
}

function isRequest(r: any): r is RollRequest {
  return (
    r &&
    Array.isArray(r.dice) &&
    r.dice.length > 0 &&
    r.dice.every(isGroup) &&
    r.dice.reduce((n: number, g: DieGroup) => n + rollsOf(g), 0) <= MAX_DICE_PER_ROLL &&
    isInt(r.modifier, -MAX_MODIFIER, MAX_MODIFIER) &&
    (r.floor === undefined || isInt(r.floor, 0, MAX_MODIFIER)) &&
    KEEP_MODES.includes(r.keepMode) &&
    isInt(r.keepCount, 1, MAX_DICE_PER_ROLL)
  );
}

const isPreset = (p: any): p is Preset =>
  p &&
  typeof p.id === "string" &&
  typeof p.name === "string" &&
  p.name.trim() !== "" &&
  isRequest(p.request) &&
  (p.damage === undefined || isRequest(p.damage)) &&
  (p.critAt === undefined || isInt(p.critAt, 2, 20));

export function loadPresets(): Preset[] {
  try {
    const raw = localStorage.getItem(STORAGE_KEY);
    if (raw === null) return DEFAULT_PRESETS;
    const parsed = JSON.parse(raw);
    if (!Array.isArray(parsed)) return DEFAULT_PRESETS;
    return parsed.filter(isPreset).map((p) => ({ ...p, request: moveKeepRule(p.request), damage: p.damage && moveKeepRule(p.damage) }));
  } catch {
    return DEFAULT_PRESETS;
  }
}

export function savePresets(presets: Preset[]): void {
  try {
    localStorage.setItem(STORAGE_KEY, JSON.stringify(presets));
  } catch {
  }
}
