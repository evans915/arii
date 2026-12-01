// /v1/host/<room>           host's control socket
// /v1/join/<room>           guest, gets "ready" once paired
// /v1/accept/<room>/<pair>  host's data socket for one guest
import { DurableObject } from "cloudflare:workers";
import { joinPage } from "./join";

export interface Env {
  ROOMS: DurableObjectNamespace<Room>;
  RELAY_KEYS?: string;
}

async function sha256(s: string): Promise<ArrayBuffer> {
  return crypto.subtle.digest("SHA-256", new TextEncoder().encode(s));
}

const INVITE = /^invite_(\d{1,12})_([0-9a-f]{64})$/;

async function isPass(token: string, room: string, key: string): Promise<boolean> {
  const m = token.match(INVITE);
  if (!m || Number(m[1]) * 1000 < Date.now()) return false;
  const bytes = new TextEncoder();
  const hmac = await crypto.subtle.importKey("raw", bytes.encode(key), { name: "HMAC", hash: "SHA-256" }, false, ["verify"]);
  const sig = Uint8Array.from(m[2].match(/../g)!, (hex) => parseInt(hex, 16));
  return crypto.subtle.verify("HMAC", hmac, sig, bytes.encode(`arii invite v1\n${room}\n${m[1]}`));
}

async function checkKey(request: Request, env: Env, joining?: string): Promise<Response | null> {
  const keys = (env.RELAY_KEYS ?? "")
    .split(",")
    .map((k) => k.trim())
    .filter(Boolean);
  if (keys.length === 0) return new Response("relay has no access keys configured\n", { status: 503 });

  const m = (request.headers.get("Authorization") ?? "").match(/^Bearer\s+(.+)$/);
  if (m) {
    const token = m[1].trim();
    const given = await sha256(token);
    let ok = false;
    // Always checks every key, so timing doesn't show which one matched.
    for (const k of keys) {
      if (crypto.subtle.timingSafeEqual(given, await sha256(k))) ok = true;
      if (joining && (await isPass(token, joining, k))) ok = true;
    }
    if (ok) return null;
  }
  return new Response("missing or wrong access key\n", { status: 401, headers: { "WWW-Authenticate": "Bearer" } });
}

const MAX_GUESTS = 15;
const MAX_MESSAGE = 256 * 1024;
const MAX_PAIR_BYTES = 64 * 1024 * 1024;
const PATH = /^\/v1\/(host|join|accept)\/([0-9a-f]{32})(?:\/([0-9a-f]{16}))?$/;

type Attachment = { role: "host" | "guest" | "accept"; pair?: string };

export default {
  async fetch(request: Request, env: Env): Promise<Response> {
    const url = new URL(request.url);
    if (url.pathname === "/" || url.pathname === "/health") {
      return new Response("arii relay: ok\n", { headers: { "content-type": "text/plain" } });
    }
    if (url.pathname === "/join" || url.pathname === "/join/") return joinPage();
    if (!url.pathname.startsWith("/v1/")) return new Response("not found\n", { status: 404 });

    const m = url.pathname.match(PATH);
    const denied = await checkKey(request, env, m?.[1] === "join" ? m[2] : undefined);
    if (denied) return denied;
    if (url.pathname === "/v1/check") return new Response(null, { status: 204 });

    if (!m || (m[1] === "accept") !== (m[3] !== undefined)) {
      return new Response("not found\n", { status: 404 });
    }
    if (request.headers.get("Upgrade")?.toLowerCase() !== "websocket") {
      return new Response("expected a WebSocket upgrade\n", { status: 426 });
    }
    const stub = env.ROOMS.get(env.ROOMS.idFromName(m[2]));
    return stub.fetch(request);
  },
} satisfies ExportedHandler<Env>;

export class Room extends DurableObject<Env> {
  private bytes = new Map<string, number>();

  constructor(ctx: DurableObjectState, env: Env) {
    super(ctx, env);
    ctx.setWebSocketAutoResponse(new WebSocketRequestResponsePair("ping", "pong"));
  }

  async fetch(request: Request): Promise<Response> {
    const [, , role, , pair] = new URL(request.url).pathname.split("/");
    const { 0: client, 1: server } = new WebSocketPair();

    const refuse = (code: number, reason: string) => {
      this.ctx.acceptWebSocket(server, ["refused"]);
      server.close(code, reason);
      return new Response(null, { status: 101, webSocket: client });
    };

    switch (role) {
      case "host": {
        for (const old of this.ctx.getWebSockets("host")) safeClose(old, 4409, "replaced by a new host connection");
        this.accept(server, ["host"], { role: "host" });
        break;
      }
      case "join": {
        const host = this.open("host")[0];
        if (!host) return refuse(4404, "no session with that code is running");
        if (this.open("guest").length >= MAX_GUESTS) return refuse(4429, "the table is full");
        const id = randomHex(8);
        this.accept(server, ["guest", `g:${id}`], { role: "guest", pair: id });
        host.send(JSON.stringify({ type: "guest", id }));
        break;
      }
      case "accept": {
        const guest = this.open(`g:${pair}`)[0];
        if (!guest) return refuse(4404, "that guest has gone");
        if (this.ctx.getWebSockets(`a:${pair}`).length > 0) return refuse(4409, "already paired");
        this.accept(server, ["accept", `a:${pair}`], { role: "accept", pair });
        guest.send("ready");
        break;
      }
      default:
        return new Response("not found\n", { status: 404 });
    }
    const headers: HeadersInit = role === "host" ? { "Arii-Invites": "1" } : {};
    return new Response(null, { status: 101, webSocket: client, headers });
  }

  // getWebSockets can also return sockets that are still closing.
  private open(tag: string): WebSocket[] {
    return this.ctx.getWebSockets(tag).filter((ws) => ws.readyState === WebSocket.READY_STATE_OPEN);
  }

  private accept(ws: WebSocket, tags: string[], att: Attachment) {
    this.ctx.acceptWebSocket(ws, tags);
    ws.serializeAttachment(att);
  }

  async webSocketMessage(ws: WebSocket, message: string | ArrayBuffer) {
    const att = ws.deserializeAttachment() as Attachment | null;
    if (!att || att.role === "host" || !att.pair) return;
    if (typeof message === "string") return;

    if (message.byteLength > MAX_MESSAGE) {
      this.closePair(att.pair, 4413, "message too big");
      return;
    }
    const used = (this.bytes.get(att.pair) ?? 0) + message.byteLength;
    this.bytes.set(att.pair, used);
    if (used > MAX_PAIR_BYTES) {
      this.closePair(att.pair, 4429, "relay quota used up for this connection");
      return;
    }

    const peer = this.ctx.getWebSockets(att.role === "guest" ? `a:${att.pair}` : `g:${att.pair}`)[0];
    peer?.send(message);
  }

  async webSocketClose(ws: WebSocket, code: number, reason: string) {
    this.cleanup(ws, code === 1000);
  }

  async webSocketError(ws: WebSocket) {
    this.cleanup(ws, false);
  }

  private cleanup(ws: WebSocket, onPurpose: boolean) {
    const att = ws.deserializeAttachment() as Attachment | null;
    safeClose(ws, 1000, "bye");
    if (!att) return;
    if (att.role === "host") {
      const others = this.open("host").filter((h) => h !== ws);
      // If the host just dropped, keep the guests so it can reconnect.
      if (onPurpose && others.length === 0) {
        for (const g of this.ctx.getWebSockets("guest")) safeClose(g, 4410, "the host left");
        for (const a of this.ctx.getWebSockets("accept")) safeClose(a, 4410, "the host left");
        this.bytes.clear();
      }
    } else if (att.pair) {
      this.closePair(att.pair, 1000, "peer left");
    }
  }

  private closePair(pair: string, code: number, reason: string) {
    for (const s of [...this.ctx.getWebSockets(`g:${pair}`), ...this.ctx.getWebSockets(`a:${pair}`)]) safeClose(s, code, reason);
    this.bytes.delete(pair);
  }
}

function safeClose(ws: WebSocket, code: number, reason: string) {
  try {
    ws.close(code, reason);
  } catch {
  }
}

function randomHex(bytes: number): string {
  const b = crypto.getRandomValues(new Uint8Array(bytes));
  return Array.from(b, (x) => x.toString(16).padStart(2, "0")).join("");
}
