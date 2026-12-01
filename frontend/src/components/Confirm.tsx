import { useEffect, useState } from "react";

export function Confirm({ label, onConfirm }: { label: string; onConfirm: () => void }) {
  const [sure, setSure] = useState(false);
  useEffect(() => {
    if (!sure) return;
    const id = setTimeout(() => setSure(false), 3000);
    return () => clearTimeout(id);
  }, [sure]);
  return (
    <button
      onClick={() => {
        setSure(!sure);
        if (sure) onConfirm();
      }}
      className={sure ? "font-semibold text-fumble" : "text-dust underline decoration-dust/40 underline-offset-2 hover:text-chalk"}
    >
      {sure ? `${label}? Click again` : label}
    </button>
  );
}
