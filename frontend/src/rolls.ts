import { Audience, SessionRole, type DieResult, type RollEvent, type RollRequest, type RollResponse, type SessionState } from "./api";
import { counted, rollsOf } from "./dice";
import { notation } from "./notation";

export type RollTo = Exclude<Audience, Audience.$zero> | "private";

export const ROLL_TO: Record<RollTo, { label: string; hint: string }> = {
  [Audience.AudienceEveryone]: { label: "Everyone", hint: "Everyone at the table sees it" },
  [Audience.AudienceDM]: { label: "DM only", hint: "Only you and the DM see it" },
  [Audience.AudienceBlind]: { label: "Blind", hint: "Only the DM sees it, not even you" },
  private: { label: "Private", hint: "Only you see it, unless you reveal it" },
};

export function rollOptions(s: SessionState): RollTo[] {
  if (s.role === SessionRole.RoleNone || !s.dmId) return [Audience.AudienceEveryone];
  if (isDM(s)) return ["private", Audience.AudienceEveryone];
  return [Audience.AudienceEveryone, Audience.AudienceDM, Audience.AudienceBlind];
}

export const isDM = (s: SessionState): boolean => s.dmId !== "" && s.dmId === s.selfId;

export interface Damage {
  name: string;
  request: RollRequest;
  critAt?: number;
}

export interface HistoryEntry {
  id: number;
  rollId?: string;
  at: Date;
  notation: string;
  label?: string;
  player?: string;
  remote?: boolean;
  dm?: boolean;
  as?: string;
  for?: string;
  only?: "private" | "dm";
  revealed?: boolean;
  // Set while this device can still change or reveal the roll.
  ref?: string;
  canReveal?: boolean;
  shared?: boolean;
  updated?: boolean;
  damage?: Damage;
  request: RollRequest;
  response: RollResponse;
}

export function naturalD20({ dice }: RollResponse): number | undefined {
  const d20s = (dice ?? []).filter((d) => d.sides === 20 && !d.dropped && !d.subtract);
  return d20s.length === 1 ? counted(d20s[0]) : undefined;
}

// The total before any minimum total.
export const plainTotal = ({ dice, modifier }: RollResponse): number =>
  (dice ?? []).reduce((sum, d) => sum + (d.dropped ? 0 : d.subtract ? -counted(d) : counted(d)), modifier);

// Every number this die has had, ending with the one that counts.
export function dieValues(d: DieResult): number[] {
  const values = [...(d.past ?? []), d.value];
  // A die that always counts as its highest number doesn't need its roll shown.
  if (d.min && d.min >= d.sides && values.length === 1) return [d.min];
  return counted(d) === d.value ? values : [...values, counted(d)];
}

export function isAdded(request: RollRequest, dice: DieResult[], index: number): boolean {
  const added = (request.dice ?? []).reduce((n, g) => n + (g.added ? rollsOf(g) : 0), 0);
  return index >= dice.length - added;
}

export const wasChanged = ({ request, response }: HistoryEntry): boolean =>
  Boolean(request.addedModifier) || (request.dice ?? []).some((g) => g.added) || (response.dice ?? []).some((d) => d.past?.length);

// The newest roll you've made, or the newest for each NPC and blind roll.
export function canChange(entry: HistoryEntry, history: HistoryEntry[]): boolean {
  if (!entry.ref) return false;
  const newest = history.find((e) => e.ref && e.as === entry.as && e.for === entry.for);
  return newest?.id === entry.id;
}

export const remoteEntry = (id: number, ev: RollEvent, selfId = ""): HistoryEntry => ({
  id,
  rollId: ev.id,
  at: new Date(ev.at),
  notation: notation(ev.request),
  label: ev.label || undefined,
  player: ev.playerId === selfId ? "You" : ev.player,
  remote: ev.playerId !== selfId,
  dm: ev.dm,
  as: ev.as || undefined,
  for: ev.for || undefined,
  only: ev.audience === Audience.AudienceDM ? "dm" : undefined,
  revealed: ev.revealed,
  updated: ev.changed,
  request: ev.request,
  response: ev.response,
});

// Adds new rolls, and updates any that have changed since.
export function mergeHistory(history: HistoryEntry[], entries: HistoryEntry[], limit: number): HistoryEntry[] {
  const known = new Set(history.map((e) => e.rollId));
  const fresh = entries.filter((e) => !e.rollId || !known.has(e.rollId));
  return [...fresh, ...history.map((e) => newerVersion(e, entries))].slice(0, limit);
}

export function newerVersion(entry: HistoryEntry, entries: HistoryEntry[]): HistoryEntry {
  const newer = entry.rollId && entries.find((e) => e.rollId === entry.rollId);
  return newer ? { ...newer, id: entry.id } : entry;
}

export function rollerName({ player, as, for: forPlayer }: HistoryEntry): string | undefined {
  const name = as && player ? `${as} (${player})` : player;
  return name && forPlayer ? `${name} for ${forPlayer}` : name;
}
