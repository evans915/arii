import { useEffect, useState } from "react";
import { errText, Session } from "../api";
import { isMobileApp } from "../native";

export function RelaySettingsForm({ onDone }: { onDone: () => void }) {
  const [url, setUrl] = useState("");
  const [key, setKey] = useState("");
  const [saved, setSaved] = useState(false);
  const [showKey, setShowKey] = useState(false);
  const [busy, setBusy] = useState<"" | "test" | "save">("");
  const [result, setResult] = useState<{ ok: boolean; text: string } | null>(null);

  useEffect(() => {
    Session.RelaySettings()
      .then((s) => {
        setUrl(s.url);
        setKey(s.key);
        setSaved(s.url !== "");
      })
      .catch(() => {});
  }, []);

  const run = async (what: "test" | "save", fn: () => Promise<string>) => {
    setBusy(what);
    setResult(null);
    try {
      setResult({ ok: true, text: await fn() });
      return true;
    } catch (e) {
      setResult({ ok: false, text: errText(e) });
      return false;
    } finally {
      setBusy("");
    }
  };

  const test = () => run("test", () => Session.TestRelay(url, key));

  const save = async () => {
    const ok = await run("save", async () => {
      await Session.TestRelay(url, key);
      const s = await Session.SetRelaySettings(url, key);
      setUrl(s.url);
      setSaved(true);
      return "Saved. Online play will use this relay.";
    });
    if (ok) setTimeout(onDone, 900);
  };

  const remove = () =>
    run("save", async () => {
      await Session.SetRelaySettings("", "");
      setUrl("");
      setKey("");
      setSaved(false);
      return "Relay removed. Online play is off; local network sessions still work.";
    });

  return (
    <div className="space-y-3">
      <div className="flex items-center justify-between">
        <span className="text-xs font-semibold tracking-widest text-dust uppercase">Relay for online play</span>
        <button onClick={onDone} className="text-xs text-dust hover:text-chalk">
          Back
        </button>
      </div>
      <p className="text-xs leading-relaxed text-dust">
        Online sessions go through a relay server. Get the address and access key from whoever runs it (anyone can deploy their own from the
        project's <span className="font-mono text-chalk">relay/</span> folder). Everyone at the table needs the same relay.
      </p>

      <label className="block">
        <span className="text-xs text-dust">Relay address</span>
        <input
          value={url}
          onChange={(e) => setUrl(e.target.value)}
          placeholder="relay.example.com"
          spellCheck={false}
          className="mt-1 w-full rounded-lg border border-edge bg-felt px-3 py-2 font-mono text-xs outline-none placeholder:text-dust/40 focus:border-brass/60"
        />
      </label>

      <label className="block">
        <span className="text-xs text-dust">Access key</span>
        <div className="mt-1 flex overflow-hidden rounded-lg border border-edge bg-felt focus-within:border-brass/60">
          <input
            type={showKey ? "text" : "password"}
            value={key}
            onChange={(e) => setKey(e.target.value)}
            onKeyDown={(e) => e.key === "Enter" && save()}
            placeholder="paste the key"
            spellCheck={false}
            autoComplete="off"
            className="min-w-0 flex-1 bg-transparent px-3 py-2 font-mono text-xs outline-none placeholder:text-dust/40"
          />
          <button onClick={() => setShowKey((s) => !s)} className="border-l border-edge px-3 text-xs text-dust hover:text-chalk">
            {showKey ? "Hide" : "Show"}
          </button>
        </div>
      </label>

      <div className="flex gap-2">
        <button
          onClick={test}
          disabled={busy !== "" || !url.trim()}
          className="flex-1 rounded-lg border border-edge py-2 text-sm text-dust hover:border-brass/60 hover:text-chalk disabled:opacity-50"
        >
          {busy === "test" ? "Testing…" : "Test"}
        </button>
        <button
          onClick={save}
          disabled={busy !== "" || !url.trim() || !key.trim()}
          className="flex-1 rounded-lg bg-gradient-to-b from-brass to-brass-deep py-2 text-sm font-semibold text-ink hover:brightness-110 disabled:opacity-50"
        >
          {busy === "save" ? "Checking…" : "Save"}
        </button>
      </div>

      {result && <p className={`text-xs ${result.ok ? "text-luck" : "text-fumble"}`}>{result.text}</p>}

      {saved && (
        <button onClick={remove} disabled={busy !== ""} className="text-xs text-dust underline decoration-dust/40 underline-offset-2 hover:text-fumble">
          Remove relay
        </button>
      )}
      <p className="text-[11px] text-dust/70">Saved on this {isMobileApp() ? "device" : "computer"} only. The key is sent only to the relay, over an encrypted connection.</p>
    </div>
  );
}
