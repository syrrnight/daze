/**
 * Relay for paired Daze devices that are not on the same network.
 *
 * A device keeps one WebSocket open to its own Inbox (`GET /ws?id=<deviceId>`, header `x-relay-secret`).
 * Another device calls it with `POST /r/<deviceId>` carrying the same signed `x-daze-auth` header it would use
 * on the LAN, plus `x-method`/`x-target`. The Inbox forwards the request down the socket, the device checks the
 * signature itself (the relay never holds a pairing key and cannot forge or alter a call), and the answer comes back.
 *
 * shortcut: a device's first connection claims its id by its secret (trust on first use); to reclaim a lost id, wait for it
 * to expire (30 days unused) or pick a new id.
 */
interface Env {
  INBOX: DurableObjectNamespace;
  CALL_LIMIT: { limit(o: { key: string }): Promise<{ success: boolean }> };
}

const ID = /^[A-Za-z0-9-]{8,64}$/;
const MAX_BODY = 64 * 1024;

export default {
  async fetch(req: Request, env: Env): Promise<Response> {
    const url = new URL(req.url);
    if (url.pathname === "/health") return new Response("ok");
    let id = "";
    if (url.pathname === "/ws") id = url.searchParams.get("id") ?? "";
    else if (url.pathname.startsWith("/r/")) id = url.pathname.slice(3);
    else return new Response("not found", { status: 404 });
    if (!ID.test(id)) return new Response("bad id", { status: 400 });
    if (url.pathname !== "/ws") {
      const ip = req.headers.get("cf-connecting-ip") ?? "x";
      if (!(await env.CALL_LIMIT.limit({ key: ip })).success) return new Response("slow down", { status: 429 });
    }
    return env.INBOX.get(env.INBOX.idFromName(id)).fetch(req);
  },
};

type Pending = { resolve: (r: Response) => void; timer: ReturnType<typeof setTimeout> };

export class Inbox implements DurableObject {
  private pending = new Map<string, Pending>();
  constructor(private state: DurableObjectState, _env: Env) {}

  async fetch(req: Request): Promise<Response> {
    const url = new URL(req.url);
    if (url.pathname === "/ws") return this.connect(req);
    return this.forward(req);
  }

  private async connect(req: Request): Promise<Response> {
    if (req.headers.get("upgrade") !== "websocket") return new Response("expected websocket", { status: 426 });
    const secret = req.headers.get("x-relay-secret") ?? "";
    if (secret.length < 24) return new Response("secret too short", { status: 400 });
    const hash = await sha256(secret);
    const stored = await this.state.storage.get<string>("hash");
    if (stored && stored !== hash) return new Response("id taken", { status: 403 });
    if (!stored) await this.state.storage.put("hash", hash);
    for (const old of this.state.getWebSockets()) old.close(1000, "replaced");
    const pair = new WebSocketPair();
    this.state.acceptWebSocket(pair[1]);
    return new Response(null, { status: 101, webSocket: pair[0] });
  }

  private async forward(req: Request): Promise<Response> {
    const socket = this.state.getWebSockets()[0];
    if (!socket) return new Response("device offline", { status: 503 });
    const body = new Uint8Array(await req.arrayBuffer());
    if (body.length > MAX_BODY) return new Response("too large", { status: 413 });
    const id = crypto.randomUUID();
    const headers: Record<string, string> = {};
    const auth = req.headers.get("x-daze-auth");
    if (auth) headers["x-daze-auth"] = auth;
    socket.send(JSON.stringify({
      id, method: req.headers.get("x-method") ?? "GET", target: req.headers.get("x-target") ?? "/",
      headers, body: btoa(String.fromCharCode(...body)),
    }));
    return new Promise<Response>((resolve) => {
      const timer = setTimeout(() => { this.pending.delete(id); resolve(new Response("device did not answer", { status: 504 })); }, 15000);
      this.pending.set(id, { resolve, timer });
    });
  }

  webSocketMessage(_ws: WebSocket, message: string | ArrayBuffer) {
    if (typeof message !== "string") return;
    let m: { id?: string; code?: number; text?: string };
    try { m = JSON.parse(message); } catch { return; }
    const p = m.id ? this.pending.get(m.id) : undefined;
    if (!p || !m.id) return;
    clearTimeout(p.timer);
    this.pending.delete(m.id);
    p.resolve(new Response(m.text ?? "", { status: m.code ?? 502 }));
  }
}

async function sha256(s: string): Promise<string> {
  const d = await crypto.subtle.digest("SHA-256", new TextEncoder().encode(s));
  return [...new Uint8Array(d)].map((b) => b.toString(16).padStart(2, "0")).join("");
}
