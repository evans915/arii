import { useEffect, useState } from "react";
import type { RollRequest } from "../api";
import { notation } from "../notation";
import type { Preset } from "../presets";
import { PresetForm, type PresetDraft } from "./PresetForm";
import { useDismiss } from "../useDismiss";

const VISIBLE = 6;
const SEARCH_AT = 10;

interface Props {
  presets: Preset[];
  request: RollRequest | null;
  rolling: boolean;
  onRoll: (p: Preset) => void;
  onPromote: (id: string) => void;
  onSave: (preset: Omit<Preset, "id">, id?: string) => void;
  onRemove: (id: string) => void;
}

export function PresetBar({ presets, request, rolling, onRoll, onPromote, onSave, onRemove }: Props) {
  const [editing, setEditing] = useState<PresetDraft | null>(null);
  const [open, setOpen] = useState(false);
  const [query, setQuery] = useState("");
  const menuRef = useDismiss(open, () => setOpen(false));

  const inline = presets.slice(0, VISIBLE);
  const overflow = presets.slice(VISIBLE);
  const q = query.trim().toLowerCase();
  const listed = q
    ? presets.filter((p) => p.name.toLowerCase().includes(q) || notation(p.request).toLowerCase().includes(q))
    : overflow;

  useEffect(() => {
    if (overflow.length === 0) setOpen(false);
  }, [overflow.length]);

  useEffect(() => {
    if (!open) setQuery("");
  }, [open]);

  return (
    <div className="flex min-h-[2.25rem] flex-wrap items-center gap-2">
      <span className="mr-1 text-xs font-semibold tracking-widest text-dust uppercase">Presets</span>
      {presets.length === 0 && <span className="text-sm text-dust/70">None saved.</span>}

      {inline.map((p) => (
        <div key={p.id} className="group flex items-center overflow-hidden rounded-lg border border-edge bg-panel hover:border-brass/60">
          <button
            onClick={() => onRoll(p)}
            disabled={rolling}
            className="flex max-w-[14rem] items-baseline gap-2 py-1.5 pr-2 pl-3 disabled:opacity-60"
            title={`Roll ${p.name}: ${notation(p.request)}`}
          >
            <span className="truncate text-sm font-medium">{p.name}</span>
            <span className="shrink-0 font-mono text-xs text-dust group-hover:text-brass">{notation(p.request)}</span>
          </button>
          <button
            onClick={() => setEditing(p)}
            className="px-2 py-1.5 text-dust/60 hover:bg-edge hover:text-chalk"
            aria-label={`Edit preset ${p.name}`}
            title="Edit preset"
          >
            ✎
          </button>
        </div>
      ))}

      {overflow.length > 0 && (
        <div ref={menuRef} className="relative">
          <button
            onClick={() => setOpen((o) => !o)}
            aria-expanded={open}
            aria-haspopup="menu"
            className={`rounded-lg border px-3 py-1.5 text-sm transition ${
              open ? "border-brass/60 text-chalk" : "border-edge text-dust hover:border-brass/60 hover:text-chalk"
            }`}
          >
            More ({overflow.length}) <span className="text-xs">{open ? "▴" : "▾"}</span>
          </button>
          {open && (
            <div className="absolute left-0 z-20 mt-1 w-72 overflow-hidden rounded-lg border border-edge bg-panel shadow-[0_12px_32px_rgba(0,0,0,0.45)]">
              {presets.length >= SEARCH_AT && (
                <input
                  autoFocus
                  value={query}
                  onChange={(e) => setQuery(e.target.value)}
                  placeholder="Search all presets…"
                  className="w-full border-b border-edge bg-transparent px-3 py-2 text-sm outline-none placeholder:text-dust/50"
                  aria-label="Search presets"
                />
              )}
              <ul role="menu" className="max-h-72 overflow-y-auto py-1">
                {listed.length === 0 && <li className="px-3 py-2 text-sm text-dust/70">No matches.</li>}
                {listed.map((p) => (
                  <li key={p.id} className="group flex items-center hover:bg-edge/60">
                    <button
                      role="menuitem"
                      onClick={() => {
                        onRoll(p);
                        if (presets.indexOf(p) >= VISIBLE) onPromote(p.id);
                        setOpen(false);
                      }}
                      disabled={rolling}
                      className="flex min-w-0 flex-1 items-baseline justify-between gap-3 px-3 py-2 text-left disabled:opacity-60"
                      title={`Roll ${p.name}`}
                    >
                      <span className="truncate text-sm font-medium">{p.name}</span>
                      <span className="shrink-0 font-mono text-xs text-dust group-hover:text-brass">{notation(p.request)}</span>
                    </button>
                    <button
                      onClick={() => {
                        setOpen(false);
                        setEditing(p);
                      }}
                      className="px-3 py-2 text-dust/60 hover:text-chalk"
                      aria-label={`Edit preset ${p.name}`}
                      title="Edit preset"
                    >
                      ✎
                    </button>
                  </li>
                ))}
              </ul>
            </div>
          )}
        </div>
      )}

      <button
        onClick={() => request && setEditing({ request })}
        disabled={!request}
        className="rounded-lg border border-dashed border-edge px-3 py-1.5 text-sm text-dust hover:border-brass/60 hover:text-chalk disabled:cursor-not-allowed disabled:opacity-40"
        title={request ? `Save ${notation(request)} as a one-click preset` : "Build a roll first"}
      >
        + Save current roll
      </button>

      {editing && (
        <PresetForm
          preset={editing}
          onSave={(saved) => {
            onSave(saved, editing.id);
            setEditing(null);
          }}
          onRemove={
            editing.id
              ? () => {
                  onRemove(editing.id!);
                  setEditing(null);
                }
              : undefined
          }
          onClose={() => setEditing(null)}
        />
      )}
    </div>
  );
}
