// Go slices can be null, so use ?? [].
export { HybridRoller as Roller, KeepMode } from "../bindings/arii/internal/roller";
export type {
  DieGroup,
  DieResult,
  RollChange,
  RollRequest,
  RollResponse,
  Status as EntropyStatus,
} from "../bindings/arii/internal/roller";

export { Audience, CombatOp, Manager as Session, Mode as SessionMode, Role as SessionRole } from "../bindings/arii/internal/session";
export type { Combat, Combatant, CombatChange, JoinResult, NewCombatant, RollAsk, RollEvent, SharedRoll, State as SessionState } from "../bindings/arii/internal/session";

export { AppLink, SessionAsk, SessionBlind, SessionError, SessionHistory, SessionRevealed, SessionRoll, SessionState as SessionStateChanged } from "../bindings/events";
export { Clipboard, Events } from "@wailsio/runtime";

export const errText = (e: unknown): string =>
  typeof e === "string" ? e : e instanceof Error && e.message ? e.message : "Something went wrong";
