import { MAX_NAME_LENGTH } from "../limits";
import { MAIN_BUTTON, Modal, OTHER_BUTTON } from "./Modal";

interface Props {
  relay: string;
  name: string;
  inSession: boolean;
  busy: boolean;
  error: string;
  onName: (name: string) => void;
  onJoin: () => void;
  onDecline: () => void;
}

export function InviteDialog({ relay, name, inSession, busy, error, onName, onJoin, onDecline }: Props) {
  if (inSession) {
    return (
      <Modal title="You're already in a session" onCancel={onDecline}>
        <p className="text-dust">To join the other game, leave this session and open the invite link again.</p>
        <button onClick={onDecline} className={OTHER_BUTTON}>
          Close
        </button>
      </Modal>
    );
  }
  return (
    <Modal title="You've been invited to a game" onCancel={busy ? undefined : onDecline}>
      <label className="block text-left">
        <span className="text-xs font-semibold tracking-widest text-dust uppercase">Your name</span>
        <input
          value={name}
          onChange={(e) => onName(e.target.value)}
          onKeyDown={(e) => e.key === "Enter" && !busy && onJoin()}
          maxLength={MAX_NAME_LENGTH}
          placeholder="Player"
          className="mt-1 w-full rounded-xl border border-edge bg-felt px-4 py-3 outline-none placeholder:text-dust/50 focus:border-brass/60"
        />
      </label>
      {error && <p className="text-sm text-fumble first-letter:uppercase">{error}</p>}
      <div className="space-y-3">
        <button onClick={onJoin} disabled={busy} className={MAIN_BUTTON}>
          {busy ? "Joining…" : "Join"}
        </button>
        <button onClick={onDecline} disabled={busy} className={OTHER_BUTTON}>
          Decline
        </button>
      </div>
      <p className="text-xs text-dust">
        This game uses the relay at <span className="font-mono break-all text-chalk">{relay}</span>. Only join if you trust whoever sent you the link.
      </p>
    </Modal>
  );
}
