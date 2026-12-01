import type { Mode } from "../dice";

const MODES: { id: Mode; label: string }[] = [
  { id: "normal", label: "Normal" },
  { id: "advantage", label: "Adv" },
  { id: "disadvantage", label: "Dis" },
];

export function ModePicker({ mode, onChange }: { mode: Mode; onChange: (mode: Mode) => void }) {
  return (
    <div role="group" aria-label="Advantage" className="flex gap-1 rounded-full border border-edge bg-panel p-1 text-xs">
      {MODES.map((m) => (
        <button
          key={m.id}
          onClick={() => onChange(m.id)}
          aria-pressed={m.id === mode}
          className={`rounded-full px-2.5 py-1.5 font-medium md:py-1 ${m.id === mode ? "bg-brass text-ink" : "text-dust hover:text-chalk"}`}
        >
          {m.label}
        </button>
      ))}
    </div>
  );
}
