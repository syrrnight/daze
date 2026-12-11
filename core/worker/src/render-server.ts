import { randomBytes } from "node:crypto";
import { createServer, type IncomingMessage, type Server, type ServerResponse } from "node:http";
import { pathToFileURL } from "node:url";
import { WebSocket, WebSocketServer } from "ws";
import * as P from "./party.ts";
import { invitePage } from "./invite.ts";

const allowedOrigins = new Set([
  "https://daze.icu",
  "https://web.daze.icu",
  "https://daze.pages.dev",
  "https://canvas.daze.icu",
  "http://localhost:5173",
]);
const socketProtocol = "daze.v1";
const socketTokenPrefix = "daze.token.";
const noParty = P.fail(404, "no_such_party", "No party with that code.");
const badToken = P.fail(401, "bad_token", "This device is not a member of that party.");

type Room = {
  party: P.Party;
  sockets: Set<WebSocket>;
  buckets: Map<string, ReturnType<typeof P.freshBuckets>>;
  lastStateAt: number;
};

function isFail(value: unknown): value is P.Fail {
  return !!value && typeof value === "object" && "status" in value && "error" in value;
}

function json(res: ServerResponse, status: number, body: unknown, origin: string | undefined) {
  const headers: Record<string, string> = { "content-type": "application/json; charset=utf-8", "cache-control": "no-store" };
  if (origin && allowedOrigins.has(origin)) {
    headers["access-control-allow-origin"] = origin;
    headers.vary = "Origin";
  }
  res.writeHead(status, headers).end(JSON.stringify(body));
}

function error(res: ServerResponse, failure: P.Fail, origin?: string) {
  json(res, failure.status, { error: failure.error, message: failure.message }, origin);
}

async function readJson(req: IncomingMessage): Promise<unknown | P.Fail> {
  const chunks: Buffer[] = [];
  let length = 0;
  for await (const chunk of req) {
    const bytes = Buffer.isBuffer(chunk) ? chunk : Buffer.from(chunk);
    length += bytes.byteLength;
    if (length > P.MAX_BYTES) return P.fail(413, "request_too_large", "Request body is too large.");
    chunks.push(bytes);
  }
  try {
    return JSON.parse(Buffer.concat(chunks).toString("utf8"));
  } catch {
    return P.fail(422, "invalid_json", "Malformed JSON body.");
  }
}

function bearer(req: IncomingMessage): string {
  return req.headers.authorization?.match(/^bearer\s+(.+)$/i)?.[1].trim() ?? "";
}

function ipOf(req: IncomingMessage): string {
  const forwarded = req.headers["x-forwarded-for"];
  return (Array.isArray(forwarded) ? forwarded[0] : forwarded)?.split(",")[0]?.trim() || req.socket.remoteAddress || "unknown";
}

function createRateLimiter() {
  const buckets = new Map<string, P.Bucket>();
  return (scope: string, key: string, capacity: number, windowSeconds: number) => {
    const now = Date.now();
    const bucketKey = `${scope}:${key}`;
    const bucket = buckets.get(bucketKey) ?? { tokens: capacity, at: now };
    bucket.tokens = Math.min(capacity, bucket.tokens + Math.max(0, now - bucket.at) * capacity / (windowSeconds * 1000));
    bucket.at = now;
    buckets.set(bucketKey, bucket);
    if (bucket.tokens < 1) return false;
    bucket.tokens -= 1;
    if (buckets.size > 10_000) {
      for (const [candidate, value] of buckets) {
        if (now - value.at > windowSeconds * 1000 || buckets.size > 8_000) buckets.delete(candidate);
        if (buckets.size <= 8_000) break;
      }
    }
    return true;
  };
}

export function createRenderServer(): { server: Server; close: () => Promise<void> } {
  const rooms = new Map<string, Room>();
  const allow = createRateLimiter();
  const sockets = new WebSocketServer({
    noServer: true,
    maxPayload: P.MAX_BYTES,
    perMessageDeflate: false,
    handleProtocols: (protocols) => protocols.has(socketProtocol) ? socketProtocol : false,
  });

  const connected = (room: Room) => (memberId: string) =>
    [...room.sockets].some((socket) => socket.readyState === WebSocket.OPEN && socket.memberId === memberId);

  const send = (socket: WebSocket, frame: unknown) => {
    if (socket.readyState === WebSocket.OPEN) socket.send(JSON.stringify(frame));
  };

  const broadcast = (room: Room, frame: unknown, except?: WebSocket) => {
    for (const socket of room.sockets) if (socket !== except) send(socket, frame);
    if ((frame as { type?: string }).type === "state") room.lastStateAt = Date.now();
  };

  const removeRoom = (code: string, room: Room) => {
    rooms.delete(code);
    for (const socket of room.sockets) socket.close(1000, "party ended");
  };

  const liveRoom = (code: string): Room | undefined => {
    const room = rooms.get(code);
    if (room && P.isExpired(room.party, Date.now())) {
      removeRoom(code, room);
      return undefined;
    }
    return room;
  };

  const membership = (room: Room, member: P.Member, status = 200) => ({
    status,
    body: {
      code: room.party.code,
      token: member.token,
      you: P.memberWire(member, connected(room)(member.memberId)),
      party: P.partyWire(room.party, connected(room), Date.now()),
    },
  });

  const server = createServer(async (req, res) => {
    const url = new URL(req.url || "/", `http://${req.headers.host || "localhost"}`);
    const origin = req.headers.origin;
    const ip = ipOf(req);
    const route = `${req.method} ${url.pathname}`;

    if (req.method === "OPTIONS") {
      if (origin && !allowedOrigins.has(origin)) return res.writeHead(403).end("origin not allowed");
      res.writeHead(204, origin ? {
        "access-control-allow-origin": origin,
        vary: "Origin",
        "access-control-allow-methods": "GET, HEAD, POST, OPTIONS",
        "access-control-allow-headers": "Content-Type, Authorization, Range",
      } : {}).end();
      return;
    }
    if (origin && !allowedOrigins.has(origin)) return res.writeHead(403).end("origin not allowed");
    if (route === "GET /") return json(res, 200, { service: "daze-listen-together", website: "https://daze.icu", serverMs: Date.now() }, origin);
    if (route === "GET /healthz") return json(res, 200, { ok: true, serverMs: Date.now() }, origin);
    if (route === "GET /api/time") return json(res, 200, { serverMs: Date.now() }, origin);

    if (route === "POST /api/parties") {
      if (!allow("create", ip, 2, 60)) return error(res, P.fail(429, "create_rate_limited", "You can create up to two parties per minute. Please try again shortly."), origin);
      const body = await readJson(req);
      if (isFail(body)) return error(res, body, origin);
      const join = P.validateJoin(body);
      if (isFail(join)) return error(res, join, origin);
      for (let i = 0; i < 12; i++) {
        const code = P.newCode((n) => randomBytes(n));
        if (liveRoom(code)) continue;
        const party = P.newParty(code, Date.now(), join.maxMembers ?? 5);
        if (join.autoplayEnabled !== undefined) party.playback.autoplayEnabled = join.autoplayEnabled;
        const member = P.join(party, join, (n) => randomBytes(n), Date.now());
        if (isFail(member)) return error(res, member, origin);
        const room: Room = { party, sockets: new Set(), buckets: new Map(), lastStateAt: 0 };
        rooms.set(code, room);
        const result = membership(room, member, 201);
        return json(res, result.status, result.body, origin);
      }
      return error(res, P.fail(503, "code_exhausted", "Could not allocate a party code."), origin);
    }

    const match = url.pathname.match(/^\/(?:api\/parties|invite)\/([^/]+)(\/join|\/preview|\/leave)?$/);
    if (!match) return error(res, P.fail(404, "not_found", "Not found."), origin);
    if (!allow("party", ip, 60, 60)) return error(res, P.fail(429, "rate_limited", "Too many requests. Please try again shortly."), origin);
    let code: string;
    try {
      code = P.normaliseCode(decodeURIComponent(match[1]));
    } catch {
      code = "";
    }
    const isInvite = url.pathname.startsWith("/invite/");
    if (!P.isValidCode(code)) {
      if (isInvite) {
        res.writeHead(400, { "content-type": "text/html; charset=utf-8" }).end(invitePage({ code: match[1], active: false }, url.origin));
      } else error(res, noParty, origin);
      return;
    }
    const room = liveRoom(code);
    if (isInvite) {
      const info = room && {
        code,
        active: true,
        title: room.party.playback.track?.title,
        artist: room.party.playback.track?.artist,
        memberCount: room.party.members.length,
      };
      res.writeHead(info ? 200 : 404, { "content-type": "text/html; charset=utf-8" })
        .end(invitePage(info ?? { code, active: false }, url.origin));
      return;
    }
    if (!room) return error(res, noParty, origin);
    const tail = match[2] ?? "";
    if (req.method === "POST" && tail === "/join") {
      const body = await readJson(req);
      if (isFail(body)) return error(res, body, origin);
      const join = P.validateJoin(body);
      if (isFail(join)) return error(res, join, origin);
      const member = P.join(room.party, join, (n) => randomBytes(n), Date.now());
      if (isFail(member)) return error(res, member, origin);
      P.refreshEmptiness(room.party, connected(room), Date.now());
      const result = membership(room, member);
      return json(res, result.status, result.body, origin);
    }
    if (req.method === "GET" && tail === "/preview") {
      return json(res, 200, P.previewWire(room.party), origin);
    }
    if (req.method === "GET" && tail === "") {
      const token = bearer(req);
      if (!token) return error(res, P.fail(401, "unauthorized", "Missing bearer token."), origin);
      if (!P.authenticate(room.party, token)) return error(res, badToken, origin);
      return json(res, 200, P.partyWire(room.party, connected(room), Date.now()), origin);
    }
    if (req.method === "POST" && tail === "/leave") {
      const token = bearer(req);
      if (!token) return error(res, P.fail(401, "unauthorized", "Missing bearer token."), origin);
      const member = P.authenticate(room.party, token);
      if (!member) return error(res, badToken, origin);
      P.remove(room.party, member.memberId);
      for (const socket of room.sockets) {
        if (socket.memberId === member.memberId) {
          send(socket, { type: "bye", reason: "left" });
          socket.close(1000, "bye");
        }
      }
      P.refreshEmptiness(room.party, connected(room), Date.now());
      broadcast(room, P.membersFrame(room.party, connected(room), Date.now()));
      return json(res, 200, { ok: true }, origin);
    }
    return error(res, P.fail(404, "not_found", "Not found."), origin);
  });

  server.on("upgrade", (req, socket, head) => {
    const url = new URL(req.url || "/", `http://${req.headers.host || "localhost"}`);
    const match = url.pathname.match(/^\/ws\/parties\/([^/]+)$/);
    const origin = req.headers.origin;
    if (req.method !== "GET" || req.headers.upgrade?.toLowerCase() !== "websocket") {
      socket.write("HTTP/1.1 426 Upgrade Required\r\nConnection: close\r\n\r\n");
      return socket.destroy();
    }
    if (origin && !allowedOrigins.has(origin)) {
      socket.write("HTTP/1.1 403 Forbidden\r\nConnection: close\r\n\r\n");
      return socket.destroy();
    }
    if (!match) {
      socket.write("HTTP/1.1 404 Not Found\r\nConnection: close\r\n\r\n");
      return socket.destroy();
    }
    const code = P.normaliseCode(decodeURIComponent(match[1]));
    const room = P.isValidCode(code) ? liveRoom(code) : undefined;
    if (!room) {
      socket.write("HTTP/1.1 404 Not Found\r\nConnection: close\r\n\r\n");
      return socket.destroy();
    }
    if (!allow("party", ipOf(req), 60, 60)) {
      socket.write("HTTP/1.1 429 Too Many Requests\r\nConnection: close\r\n\r\n");
      return socket.destroy();
    }
    const protocols = (req.headers["sec-websocket-protocol"] ?? "").split(",").map((part) => part.trim()).filter(Boolean);
    const token = bearer(req) || protocols.find((protocol) => protocol.startsWith(socketTokenPrefix))?.slice(socketTokenPrefix.length) || "";
    const member = P.authenticate(room.party, token);
    if (!member) {
      socket.write("HTTP/1.1 401 Unauthorized\r\nConnection: close\r\n\r\n");
      return socket.destroy();
    }
    sockets.handleUpgrade(req, socket, head, (ws) => {
      const liveSocket = ws as WebSocket & { memberId: string };
      liveSocket.memberId = member.memberId;
      const older = [...room.sockets].filter((old) => old.memberId === member.memberId);
      room.sockets.add(liveSocket);
      for (const old of older) old.close(1000, "replaced");
      const now = Date.now();
      member.lastSeenMs = now;
      room.buckets.set(member.memberId, P.freshBuckets(now));
      P.refreshEmptiness(room.party, connected(room), now);
      send(liveSocket, { type: "welcome", you: P.memberWire(member, true), party: P.partyWire(room.party, connected(room), now), serverMs: now });
      broadcast(room, P.membersFrame(room.party, connected(room), now));

      liveSocket.on("message", (data, isBinary) => {
        if (isBinary || data.byteLength > P.MAX_BYTES) return liveSocket.close(1009, "message too large");
        let frame: Record<string, unknown>;
        try {
          frame = JSON.parse(data.toString());
        } catch {
          return;
        }
        if (!frame || typeof frame !== "object" || typeof frame.type !== "string") return;
        const current = liveRoom(code);
        const actor = current?.party.members.find((candidate) => candidate.memberId === liveSocket.memberId);
        if (!current || !actor) {
          send(liveSocket, { type: "bye", reason: "left" });
          return liveSocket.close(1000, "not a member");
        }
        const now = Date.now();
        const bucket = current.buckets.get(actor.memberId) ?? P.freshBuckets(now);
        current.buckets.set(actor.memberId, bucket);
        if (!P.spendFrame(bucket.frame, now)) return send(liveSocket, { type: "error", error: "rate_limited", message: "Too many messages at once." });
        const heartbeat = () => {
          if (now - current.lastStateAt > P.HEARTBEAT_MS) broadcast(current, P.stateFrame(current.party, now));
        };
        switch (frame.type) {
          case "ping":
            actor.lastSeenMs = now;
            send(liveSocket, { type: "pong", clientMs: frame.clientMs ?? null, serverMs: now });
            heartbeat();
            return;
          case "report":
            heartbeat();
            return;
          case "sync":
            return send(liveSocket, P.stateFrame(current.party, now));
          case "syncQueue":
            return send(liveSocket, P.queueFrame(current.party, now));
          case "control": {
            if (!P.spendControl(bucket.control, now)) return send(liveSocket, { type: "error", error: "rate_limited", message: "Too many controls at once." });
            const queueBefore = current.party.playback.queueSeq;
            const result = P.applyControl(current.party, actor, frame, now);
            if (!result.ok) return send(liveSocket, { type: "error", error: result.error, message: result.message });
            if (result.kicked) {
              for (const target of current.sockets) {
                if (target.memberId === result.kicked) {
                  send(target, { type: "bye", reason: "kicked", message: "The host removed you from this party." });
                  target.close(1000, "bye");
                }
              }
            }
            if (current.party.playback.queueSeq !== queueBefore) broadcast(current, P.queueFrame(current.party, now));
            broadcast(current, P.stateFrame(current.party, now));
            if (["kick", "setMaxMembers", "setHostOnlyControl"].includes(String(frame.action))) {
              broadcast(current, P.membersFrame(current.party, connected(current), now));
            }
            broadcast(current, P.activityFrame(actor, frame, now));
            return;
          }
        }
      });

      liveSocket.on("close", () => {
        room.sockets.delete(liveSocket);
        const memberAfterClose = room.party.members.find((candidate) => candidate.memberId === liveSocket.memberId);
        if (memberAfterClose) memberAfterClose.lastSeenMs = Date.now();
        P.refreshEmptiness(room.party, connected(room), Date.now());
        broadcast(room, P.membersFrame(room.party, connected(room), Date.now()));
      });
      liveSocket.on("error", () => liveSocket.close());
    });
  });

  const reap = setInterval(() => {
    for (const [code, room] of rooms) {
      const now = Date.now();
      const expired = P.expiredMembers(room.party, connected(room), now);
      for (const member of expired) P.remove(room.party, member.memberId);
      P.refreshEmptiness(room.party, connected(room), now);
      if (P.isExpired(room.party, now)) removeRoom(code, room);
      else if (expired.length) broadcast(room, P.membersFrame(room.party, connected(room), now));
    }
  }, 5_000);
  reap.unref();

  return {
    server,
    close: () => new Promise((resolve, reject) => {
      clearInterval(reap);
      for (const room of rooms.values()) for (const socket of room.sockets) socket.close(1001, "server stopping");
      sockets.close();
      server.close((failure) => failure ? reject(failure) : resolve());
    }),
  };
}

const isMain = process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href;
if (isMain) {
  const { server, close } = createRenderServer();
  const port = Number(process.env.PORT || "8787");
  server.listen(port, "0.0.0.0", () => console.log(`daze Render fallback listening on :${port}`));
  process.once("SIGTERM", () => void close());
  process.once("SIGINT", () => void close());
}
