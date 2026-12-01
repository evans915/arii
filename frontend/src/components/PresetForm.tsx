import { useRef, useState } from "react";
import { errText, type RollRequest } from "../api";
import { buildRequest, parseRoll } from "../dice";
import { MAX_LABEL_LENGTH } from "../limits";
import { notation } from "../notation";
import type { Preset } from "../presets";
import { Confirm } from "./Confirm";
import { MAIN_BUTTON, Modal, OTHER_BUTTON } from "./Modal";

const FIELD = "mt-1 w-full rounded-lg border border-edge bg-felt px-3 py-2 outline-none placeholder:text-dust/50 focus:border-brass/60";

export type PresetDraft = Omit<Preset, "id" | "name"> & Partial<Pick<Preset, "id" | "name">>;

interface Props {
  preset: PresetDraft;
  onSave: (preset: Omit<Preset, "id">) => void;
  onRemove?: () => void;
  onClose: () => void;
}

// If you don't change the text, this keeps the saved roll. Some old rolls can't be typed.
function readRoll(text: string, saved?: RollRequest): RollRequest {
  if (saved && text.trim() === notation(saved)) return saved;
  const { pool, modifier, floor } = parseRoll(text);
  return buildRequest(pool, modifier, "normal", floor)!;
}

export function PresetForm({ preset, onSave, onRemove, onClose }: Props) {
  const nameRef = useRef<HTMLInputElement>(null);
  const [name, setName] = useState(preset.name ?? "");
  const [roll, setRoll] = useState(notation(preset.request));
  const [damage, setDamage] = useState(preset.damage ? notation(preset.damage) : "");
  const [critAt, setCritAt] = useState(preset.critAt ?? 20);
  const [error, setError] = useState("");

  const save = () => {
    let what = "Roll";
    try {
      const request = readRoll(roll, preset.request);
      what = "Damage";
      const hit = damage.trim() ? readRoll(damage, preset.damage) : undefined;
      onSave({ name: name.trim(), request, damage: hit, critAt: hit && critAt < 20 ? critAt : undefined });
    } catch (e) {
      setError(`${what}: ${errText(e)}`);
    }
  };

  return (
    <Modal title={preset.id ? "Edit preset" : "Save preset"} onCancel={onClose} focus={nameRef}>
      <form
        className="space-y-4 text-left text-sm"
        onSubmit={(e) => {
          e.preventDefault();
          if (name.trim()) save();
        }}
      >
        <label className="block">
          Name
          <input
            ref={nameRef}
            value={name}
            onChange={(e) => setName(e.target.value)}
            maxLength={MAX_LABEL_LENGTH}
            placeholder="Longsword"
            className={FIELD}
          />
        </label>
        <RollField label="Roll" value={roll} placeholder="1d20 + 5" onChange={setRoll} />
        <RollField label="Damage (optional)" value={damage} placeholder="1d8 + 3" onChange={setDamage} />
        {damage.trim() && (
          <label className="block">
            Critical hit on
            <select value={critAt} onChange={(e) => setCritAt(Number(e.target.value))} className={FIELD}>
              <option value={20}>20</option>
              <option value={19}>19 or 20</option>
              <option value={18}>18, 19 or 20</option>
              {critAt < 18 && <option value={critAt}>{critAt} or higher</option>}
            </select>
          </label>
        )}
        {error && <p className="text-fumble">{error}</p>}
        <div className="space-y-3 pt-1">
          <button type="submit" disabled={!name.trim()} className={MAIN_BUTTON}>
            Save
          </button>
          <button type="button" onClick={onClose} className={OTHER_BUTTON}>
            Cancel
          </button>
        </div>
      </form>
      {onRemove && (
        <p className="text-sm">
          <Confirm label="Delete preset" onConfirm={onRemove} />
        </p>
      )}
    </Modal>
  );
}

function RollField({ label, value, placeholder, onChange }: { label: string; value: string; placeholder: string; onChange: (value: string) => void }) {
  return (
    <label className="block">
      {label}
      <input
        value={value}
        onChange={(e) => onChange(e.target.value)}
        placeholder={placeholder}
        spellCheck={false}
        autoCapitalize="off"
        autoComplete="off"
        className={`${FIELD} font-mono`}
      />
    </label>
  );
}
