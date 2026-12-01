import { useState } from "react";
import { openLink } from "../native";
import { Modal, OTHER_BUTTON } from "./Modal";

const RELEASES = "https://github.com/evans915/arii/releases";
const LINK = "text-brass underline underline-offset-2 hover:brightness-110";

export function AboutButton() {
  const [open, setOpen] = useState(false);
  return (
    <>
      <button onClick={() => setOpen(true)} title="Version and licenses" className="text-dust hover:text-chalk">
        v{__VERSION__}
      </button>
      {open && <AboutDialog onClose={() => setOpen(false)} />}
    </>
  );
}

function AboutDialog({ onClose }: { onClose: () => void }) {
  const [licenses, setLicenses] = useState("");

  const showLicenses = () =>
    fetch("/licenses.txt")
      .then((r) => (r.ok ? r.text() : Promise.reject()))
      .then(setLicenses)
      .catch(() => setLicenses("Couldn't open the licenses."));

  return (
    <Modal title={`arii ${__VERSION__}`} onCancel={onClose}>
      {licenses ? (
        <pre className="max-h-[60dvh] overflow-auto text-left text-[11px] whitespace-pre-wrap text-dust select-text">{licenses}</pre>
      ) : (
        <div className="space-y-3 text-sm">
          <p>
            <a href={RELEASES} target="_blank" rel="noreferrer" onClick={(e) => openLink(e, RELEASES)} className={LINK}>
              See all versions
            </a>
          </p>
          <p>
            <button onClick={showLicenses} className={LINK}>
              Licenses
            </button>
          </p>
        </div>
      )}
      <button onClick={onClose} className={OTHER_BUTTON}>
        Close
      </button>
    </Modal>
  );
}
