import { SessionMode, SessionRole, type SessionState } from "./api";

export const IDLE_SESSION: SessionState = {
  role: SessionRole.RoleNone,
  mode: SessionMode.ModeNone,
  name: "",
  selfId: "",
  code: "",
  invite: "",
  address: "",
  addresses: [],
  members: [],
  combat: null,
  dmId: "",
  dmAway: "",
  reconnecting: false,
  ended: "",
  relayAvailable: false,
  canRejoin: false,
  rollTo: "",
};
