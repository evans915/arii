import { useEffect, useRef, useState } from "react";
import { AppLink, Clipboard, errText, Events, Session, SessionMode, SessionRole, type JoinResult, type SessionState } from "../api";
import { MAX_NAME_LENGTH } from "../limits";
import { hasBackend, isMobileApp } from "../native";
import { useDismiss } from "../useDismiss";
import { Confirm } from "./Confirm";
import { InviteDialog } from "./InviteDialog";
import { RejoinDialog } from "./RejoinDialog";
import { DMBadge } from "./RollBadges";
import { RelaySettingsForm } from "./RelaySettingsForm";

const NAME_KEY = "arii.playerName";

function loadName(): string {
  try {
    return localStorage.getItem(NAME_KEY) ?? "";
  } catch {
    return "";
  }
}

function saveName(name: string) {
  try {
    localStorage.setItem(NAME_KEY, name);
  } catch {
  }
}

interface Props {
  state: SessionState;
  onJoined: (result: JoinResult) => void;
}

export function SessionPanel({ state, onJoined }: Props) {
  const [open, setOpen] = useState(false);
  const [name, setName] = useState(loadName);
  const [code, setCode] = useState("");
  const [invite, setInvite] = useState("");
  const [checkedLink, setCheckedLink] = useState(false);
  const [busy, setBusy] = useState<"" | SessionMode | "join">("");
  const [error, setError] = useState("");
  const [copied, setCopied] = useState("");
  const [relayForm, setRelayForm] = useState(false);
  const rootRef = useDismiss(open, () => setOpen(false));

  const available = hasBackend();
  const active = state.role !== SessionRole.RoleNone;
  const members = state.members ?? [];
  const addresses = state.addresses ?? [];
  const others = Math.max(0, members.length - 1);

  const lastEnded = useRef("");
  useEffect(() => {
    if (state.ended && state.ended !== lastEnded.current) setOpen(!state.canRejoin);
    lastEnded.current = state.ended;
  }, [state.ended]);

  useEffect(() => {
    // Only shows the link. Any web page can open one, so never join here.
    const take = () =>
      Session.TakeLink()
        .then((link) => {
          if (!link) return;
          setInvite(link);
          setError("");
          setOpen(false);
        })
        .catch(() => {})
        .finally(() => setCheckedLink(true));
    take();
    return Events.On(AppLink, take);
  }, []);

  const commitName = () => {
    const n = name.trim();
    saveName(n);
    return n;
  };

  const host = async (mode: SessionMode) => {
    setBusy(mode);
    setError("");
    try {
      await Session.Host(commitName(), mode);
    } catch (e) {
      setError(errText(e));
    } finally {
      setBusy("");
    }
  };

  const join = async (link: string) => {
    if (!link.trim()) return;
    setBusy("join");
    setError("");
    try {
      onJoined(await Session.Join(link, commitName()));
      setCode("");
      setInvite("");
    } catch (e) {
      setError(errText(e));
    } finally {
      setBusy("");
    }
  };

  const copy = async (text: string) => {
    try {
      await Clipboard.SetText(text);
      setCopied(text);
      setTimeout(() => setCopied(""), 1500);
    } catch {
      setError("Couldn't copy that. Try the join code instead: you can select it by hand.");
    }
  };

  const invitedTo = linkHost(code);

  const act = (action: Promise<unknown>) => {
    setError("");
    action.catch((e) => setError(errText(e)));
  };

  return (
    <div ref={rootRef} className="relative">
      {invite && (
        <InviteDialog
          relay={linkHost(invite)}
          name={name}
          inSession={active && busy !== "join"}
          busy={busy !== ""}
          error={error}
          onName={setName}
          onJoin={() => join(invite)}
          onDecline={() => {
            setInvite("");
            setError("");
          }}
        />
      )}
      {checkedLink && !invite && state.canRejoin && busy === "" && <RejoinDialog onJoined={onJoined} />}

      <button
        onClick={() => setOpen((o) => !o)}
        aria-expanded={open}
        className={`inline-flex items-center gap-2 rounded-full border px-3 py-1 text-sm transition ${
          active ? "border-luck/40 bg-luck/5 text-luck" : open ? "border-brass/60 text-chalk" : "border-edge text-dust hover:border-brass/60 hover:text-chalk"
        }`}
      >
        {active && <span className={`h-2 w-2 rounded-full ${state.reconnecting ? "animate-pulse bg-brass" : "bg-luck"}`} />}
        {state.reconnecting ? "Reconnecting…" : state.role === SessionRole.RoleHost ? `Hosting · ${others} joined` : state.role === SessionRole.RoleGuest ? `In session · ${members.length} players` : "Session"}
        <span className="text-xs">{open ? "▴" : "▾"}</span>
      </button>

      {open && (
        <div className="absolute right-0 z-30 mt-2 max-h-[80vh] w-[min(22rem,calc(100vw-2rem))] overflow-y-auto rounded-xl border border-edge bg-panel p-4 shadow-[0_16px_40px_rgba(0,0,0,0.5)]">
          {!available && <p className="text-sm text-dust">Shared sessions work in the desktop app, not the browser preview.</p>}

          {available && !active && relayForm && <RelaySettingsForm onDone={() => setRelayForm(false)} />}

          {available && !active && !relayForm && (
            <div className="space-y-4">
              {state.ended && <p className="rounded-lg border border-brass/40 bg-brass/10 px-3 py-2 text-sm text-brass">Session ended: {state.ended}</p>}
              <label className="block">
                <span className="text-xs font-semibold tracking-widest text-dust uppercase">Your name</span>
                <input
                  value={name}
                  onChange={(e) => setName(e.target.value)}
                  maxLength={MAX_NAME_LENGTH}
                  placeholder="Player"
                  className="mt-1 w-full rounded-lg border border-edge bg-felt px-3 py-2 text-sm outline-none placeholder:text-dust/50 focus:border-brass/60"
                />
              </label>

              <div>
                <button
                  onClick={() => host(state.relayAvailable ? SessionMode.ModeRelay : SessionMode.ModeDirect)}
                  disabled={busy !== ""}
                  className="w-full rounded-lg bg-gradient-to-b from-brass to-brass-deep py-2 font-semibold text-ink transition hover:brightness-110 disabled:opacity-50"
                >
                  {busy === SessionMode.ModeRelay || (busy === SessionMode.ModeDirect && !state.relayAvailable) ? "Starting…" : "Host a session"}
                </button>
                <p className="mt-1.5 text-xs text-dust">
                  {state.relayAvailable
                    ? "You get a join code to share. Players can join from anywhere, no setup needed."
                    : "You get a join code to share with players on your network."}
                </p>
                {state.relayAvailable && (
                  <button
                    onClick={() => host(SessionMode.ModeDirect)}
                    disabled={busy !== ""}
                    className="mt-1 text-xs text-dust underline decoration-dust/40 underline-offset-2 hover:text-chalk disabled:opacity-50"
                    title="Direct connection on your local network. Works without internet."
                  >
                    {busy === SessionMode.ModeDirect ? "Starting…" : "Host on this network only (no internet needed)"}
                  </button>
                )}
              </div>

              <div className="flex items-center gap-3 text-xs text-dust">
                <span className="h-px flex-1 bg-edge" />
                or join one
                <span className="h-px flex-1 bg-edge" />
              </div>

              {invitedTo && (
                <p className="rounded-lg border border-brass/40 bg-brass/10 px-3 py-2 text-sm text-brass">
                  You've been invited to a game through <span className="font-mono text-chalk">{invitedTo}</span>. Only join if you trust whoever sent
                  you the link.
                </p>
              )}
              <div className="flex overflow-hidden rounded-lg border border-edge bg-felt focus-within:border-brass/60">
                <input
                  value={code}
                  onChange={(e) => setCode(e.target.value.includes(":") ? e.target.value : e.target.value.toUpperCase())}
                  onKeyDown={(e) => e.key === "Enter" && join(code)}
                  placeholder="Paste an invite link or join code"
                  spellCheck={false}
                  className="min-w-0 flex-1 bg-transparent px-3 py-2 font-mono text-xs tracking-wide outline-none placeholder:text-dust/40"
                  aria-label="Invite link or join code"
                />
                <button
                  onClick={() => join(code)}
                  disabled={busy !== "" || !code.trim()}
                  className="border-l border-edge px-4 text-sm text-brass hover:bg-edge disabled:text-dust/50"
                >
                  {busy === "join" ? "Joining…" : "Join"}
                </button>
              </div>

              {error && <p className="text-sm text-fumble">{error}</p>}

              <div className="flex items-center justify-between border-t border-edge pt-3 text-xs">
                <span className="text-dust">{state.relayAvailable ? "Online play: relay set up" : "Online play is off (no relay set up)"}</span>
                <button onClick={() => setRelayForm(true)} className="text-brass hover:underline">
                  {state.relayAvailable ? "Relay settings" : "Set up a relay"}
                </button>
              </div>
            </div>
          )}

          {available && state.role === SessionRole.RoleHost && (
            <div className="space-y-4">
              {state.invite ? (
                <div>
                  <button
                    onClick={() => copy(state.invite)}
                    className="w-full rounded-lg bg-gradient-to-b from-brass to-brass-deep py-2 font-semibold text-ink hover:brightness-110"
                  >
                    {copied === state.invite ? "Copied" : "Copy invite link"}
                  </button>
                  <p className="mt-1.5 text-xs text-dust">
                    Anyone with the link can join this session. They need arii installed, but not your relay's access key.
                  </p>
                </div>
              ) : (
                state.mode === SessionMode.ModeRelay && (
                  <p className="text-xs text-dust">To get invite links, update your relay (see relay/README.md).</p>
                )
              )}
              <div>
                <span className="text-xs font-semibold tracking-widest text-dust uppercase">Join code</span>
                <div className="mt-1 flex items-stretch gap-2">
                  <code className="flex-1 rounded-lg border border-brass/40 bg-brass/5 px-3 py-2 text-center font-mono text-sm font-semibold tracking-wide text-brass select-all">
                    {state.code}
                  </code>
                  <button onClick={() => copy(state.code)} className="rounded-lg border border-edge px-3 text-sm text-dust hover:border-brass/60 hover:text-chalk">
                    {copied === state.code ? "Copied" : "Copy"}
                  </button>
                </div>
                <p className="mt-1.5 text-xs text-dust">
                  <Confirm label="Make a new code" onConfirm={() => act(Session.NewCode())} /> to keep out anyone you've removed. The old code and
                  link stop working for new players. Anyone already here stays.
                </p>
              </div>

              {state.mode === SessionMode.ModeRelay && (
                <p className="text-xs leading-relaxed text-dust">
                  Players can join from anywhere through the relay at <span className="font-mono text-chalk">{state.address}</span>. Joining with the
                  code also needs its access key. Rolls are end-to-end encrypted, so the relay can't read them.
                </p>
              )}

              {state.mode === SessionMode.ModeDirect && addresses.length > 1 && (
                <label className="block">
                  <span className="text-xs font-semibold tracking-widest text-dust uppercase">Code points at</span>
                  <select
                    value={state.address.split(":")[0]}
                    onChange={(e) => act(Session.SetHostAddress(e.target.value))}
                    className="mt-1 w-full rounded-lg border border-edge bg-felt px-2 py-1.5 font-mono text-xs outline-none"
                  >
                    {addresses.map((a) => (
                      <option key={a.ip} value={a.ip}>
                        {a.ip} ({a.label})
                      </option>
                    ))}
                  </select>
                </label>
              )}

              {state.mode === SessionMode.ModeDirect && (
                <p className="text-xs leading-relaxed text-dust">
                  {isMobileApp() ? (
                    <>
                      Local network session: players on the same Wi-Fi can join right away. Keep arii open while you host; if
                      the phone sleeps or switches networks, players may be disconnected.
                    </>
                  ) : (
                    <>
                      Local network session: players on the same network can join right away. To play with anyone else, use a relay or a
                      shared VPN like Tailscale. If you use a VPN, choose its address under "Code points at" before you share the code. If
                      Windows asks, allow arii through the firewall.
                    </>
                  )}
                </p>
              )}

              <Members state={state} act={act} />

              <button onClick={() => Session.Leave()} className="w-full rounded-lg border border-fumble/40 py-2 text-sm text-fumble hover:bg-fumble/10">
                End session
              </button>
              {error && <p className="text-sm text-fumble">{error}</p>}
            </div>
          )}

          {available && state.role === SessionRole.RoleGuest && (
            <div className="space-y-4">
              {state.reconnecting && (
                <p className="rounded-lg border border-brass/40 bg-brass/10 px-3 py-2 text-sm text-brass">
                  Lost the connection, so arii is trying to reconnect. You can keep rolling: rolls you share will be sent when you're back.
                </p>
              )}
              <p className="text-sm text-dust">
                {state.mode === SessionMode.ModeRelay ? "Connected through the relay at " : "Connected directly to "}
                <span className="font-mono text-chalk">{state.address}</span>.{" "}
                {state.dmId ? "Choose who sees your rolls next to the ROLL button." : "Your rolls are shared with the table."}
              </p>
              <Members state={state} act={act} />
              <button onClick={() => Session.Leave()} className="w-full rounded-lg border border-edge py-2 text-sm text-dust hover:border-fumble/40 hover:text-fumble">
                Leave session
              </button>
              {error && <p className="text-sm text-fumble">{error}</p>}
            </div>
          )}
        </div>
      )}
    </div>
  );
}

function linkHost(text: string): string {
  if (!text.includes("://")) return "";
  try {
    const url = new URL(text.trim());
    return url.protocol === "arii:" ? linkHost(url.searchParams.get("link") ?? "") : url.host;
  } catch {
    return "";
  }
}

function Members({ state, act }: { state: SessionState; act: (action: Promise<unknown>) => void }) {
  const members = state.members ?? [];
  const hosting = state.role === SessionRole.RoleHost;
  const link = "text-brass hover:underline";
  return (
    <div>
      <span className="text-xs font-semibold tracking-widest text-dust uppercase">At the table ({members.length})</span>
      <ul className="mt-1 max-h-60 space-y-1 overflow-y-auto">
        {members.map((m) => {
          const self = m.id === state.selfId;
          return (
            <li key={m.id} className="rounded-md bg-felt px-3 py-1.5 text-sm">
              <div className="flex items-center justify-between gap-2">
                <span className="min-w-0 flex-1 truncate">
                  {m.name}
                  {self && <span className="text-dust"> (you)</span>}
                </span>
                {m.dm && <DMBadge />}
                {m.host && <span className="text-[10px] font-semibold tracking-widest text-brass uppercase">Host</span>}
              </div>
              {(hosting || (self && m.dm)) && (
                <div className="flex flex-wrap gap-x-4 py-1 text-xs">
                  {m.dm ? (
                    <button onClick={() => act(Session.SetDM(""))} className={link}>
                      {self ? "Stop being DM" : "Remove as DM"}
                    </button>
                  ) : m.dmMode ? (
                    <button onClick={() => act(Session.SetDM(m.id))} className={link}>
                      Make DM
                    </button>
                  ) : (
                    <span className="text-dust/70">Needs to update arii to be DM</span>
                  )}
                  {!self && <Confirm label="Remove" onConfirm={() => act(Session.RemovePlayer(m.id))} />}
                </div>
              )}
            </li>
          );
        })}
        {hosting && members.length === 1 && <li className="px-1 text-xs text-dust/70">Waiting for players…</li>}
      </ul>
      {state.dmAway && (
        <p className="mt-2 text-xs text-dust">
          {state.dmAway} is the DM but is disconnected. They'll still be DM when they rejoin.{" "}
          <button onClick={() => act(Session.SetDM(""))} className={link}>
            Remove as DM
          </button>
        </p>
      )}
    </div>
  );
}
