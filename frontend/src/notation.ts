import { KeepMode, type DieGroup, type RollRequest } from "./api";

const keepSuffix = (mode: KeepMode | undefined, count: number | undefined): string =>
  mode === KeepMode.KeepHighest ? `kh${count}` : mode === KeepMode.KeepLowest ? `kl${count}` : "";

export const groupNotation = (g: DieGroup): string =>
  `${g.count}d${g.sides}${keepSuffix(g.keep, g.keepCount)}${g.min ? `mi${g.min}` : ""}${g.twice ? "twice" : ""}`;

export function notation(req: RollRequest): string {
  const dice = req.dice ?? [];
  let s = dice.map((g, i) => (g.subtract ? (i ? " − " : "−") : i ? " + " : "") + groupNotation(g)).join("");
  if (req.keepMode !== KeepMode.KeepAll) {
    if (dice.length > 1) s = `(${s})`;
    s += keepSuffix(req.keepMode, req.keepCount);
  }
  if (req.modifier) s += ` ${req.modifier > 0 ? "+" : "−"} ${Math.abs(req.modifier)}`;
  if (req.floor != null) s += ` min ${req.floor}`;
  return s;
}
