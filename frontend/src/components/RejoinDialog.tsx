import { useEffect, useRef, useState } from "react";
import { errText, Session, type JoinResult } from "../api";
import { MAIN_BUTTON, Modal, OTHER_BUTTON } from "./Modal";

export function RejoinDialog({ onJoined }: { onJoined: (result: JoinResult) => void }) {
  const [error, setError] = useState("");
  const started = useRef(false);

  const rejoin = () => {
    setError("");
    Session.Rejoin()
      .then(onJoined)
      .catch((e) => setError(errText(e)));
  };

  useEffect(() => {
    if (started.current) return;
    started.current = true;
    rejoin();
  }, []);

  return (
    <Modal title={error ? "Couldn't rejoin your game" : "Rejoining your game…"}>
      <p className={error ? "text-sm text-fumble first-letter:uppercase" : "animate-pulse text-dust"}>{error || "This should only take a moment."}</p>
      <div className="space-y-3">
        {error && (
          <button onClick={rejoin} className={MAIN_BUTTON}>
            Try again
          </button>
        )}
        <button onClick={() => Session.Leave()} className={OTHER_BUTTON}>
          Leave game
        </button>
      </div>
    </Modal>
  );
}
