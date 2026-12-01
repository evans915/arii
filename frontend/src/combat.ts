import type { Combat, Combatant, RollRequest } from "./api";
import { buildRequest, parseRoll, type Mode } from "./dice";
import { MAX_NAME_LENGTH } from "./limits";

export function initiativeRequest(bonus: string, mode: Mode): RollRequest {
  const b = bonus.trim();
  const { pool, modifier } = parseRoll(b ? `1d20 ${/^[+\-−–—]/.test(b) ? "" : "+ "}${b}` : "1d20");
  if (pool.filter((g) => g.sides === 20).length !== 1) throw new Error("Leave the d20 out of the bonus: it's added for you");
  return buildRequest(pool, modifier, mode)!;
}

export function combatantNames(existing: string[], name: string, count: number): string[] {
  const base = name.trim().replace(/\s+/g, " ");
  let last = 0;
  for (const other of existing) {
    const m = other.match(/^(.*?)(?: (\d{1,4}))?$/);
    if (m && m[1].toLowerCase() === base.toLowerCase()) last = Math.max(last, Number(m[2] ?? 1));
  }
  if (count === 1 && last === 0) return [base];
  return Array.from({ length: count }, (_, i) => {
    const suffix = ` ${last + i + 1}`;
    return base.slice(0, MAX_NAME_LENGTH - suffix.length).trimEnd() + suffix;
  });
}

export const findPlayer = (combat: Combat | null, playerId: string): Combatant | undefined =>
  playerId ? combat?.order?.find((c) => c.playerId === playerId) : undefined;

export function nextUp(combat: Combat | null): Combatant | undefined {
  const ready = (combat?.order ?? []).filter((c) => c.ready);
  const i = ready.findIndex((c) => c.id === combat?.turn);
  return i >= 0 && ready.length > 1 ? ready[(i + 1) % ready.length] : undefined;
}
