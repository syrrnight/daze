import assert from "node:assert/strict";
import { after, before, test } from "node:test";
import { WebSocket } from "ws";
import { createRenderServer } from "../src/render-server.ts";

const fallback = createRenderServer();
let base = "";

before(async () => {
  await new Promise<void>((resolve) => fallback.server.listen(0, "127.0.0.1", resolve));
  const address = fallback.server.address();
  assert.ok(address && typeof address === "object");
  base = `http://127.0.0.1:${address.port}`;
});

after(async () => fallback.close());

async function nextFrame(socket: WebSocket): Promise<Record<string, unknown>> {
  return new Promise((resolve, reject) => {
    const timeout = setTimeout(() => reject(new Error("Timed out waiting for party frame")), 2_000);
    socket.once("message", (data) => {
      clearTimeout(timeout);
      resolve(JSON.parse(data.toString()) as Record<string, unknown>);
    });
    socket.once("error", (error) => {
      clearTimeout(timeout);
      reject(error);
    });
  });
}

test("Render listener exposes a health endpoint", async () => {
  const response = await fetch(`${base}/healthz`);
  assert.equal(response.status, 200);
  assert.equal((await response.json() as { ok: boolean }).ok, true);
});

test("Render listener keeps the Cloudflare party API and WebSocket protocol", async () => {
  const created = await fetch(`${base}/api/parties`, {
    method: "POST",
    headers: { "content-type": "application/json" },
    body: JSON.stringify({ userId: "user-1", deviceId: "device-1", displayName: "Host", maxMembers: 5 }),
  });
  assert.equal(created.status, 201);
  const membership = await created.json() as { code: string; token: string };
  assert.match(membership.code, /^[0-9A-HJKMNP-TV-Z]{6}$/);

  const preview = await fetch(`${base}/api/parties/${membership.code}/preview`);
  assert.equal(preview.status, 200);
  assert.equal((await preview.json() as { hostName: string }).hostName, "Host");

  const socket = new WebSocket(`${base.replace(/^http/, "ws")}/ws/parties/${membership.code}`, ["daze.v1", `daze.token.${membership.token}`]);
  try {
    const welcome = nextFrame(socket);
    await new Promise<void>((resolve, reject) => {
      socket.once("open", resolve);
      socket.once("error", reject);
    });
    assert.equal((await welcome).type, "welcome");
    const controlFrames = (async () => {
      for (let i = 0; i < 4; i++) {
        const frame = await nextFrame(socket);
        if (frame.type === "state") return frame;
      }
      return undefined;
    })();
    socket.send(JSON.stringify({
      type: "control",
      action: "setTrack",
      track: { videoId: "video-1", title: "Test track", artist: "Daze" },
      isPlaying: true,
    }));
    const state = await controlFrames;
    assert.equal(state?.type, "state");
    const snapshot = await fetch(`${base}/api/parties/${membership.code}`, {
      headers: { authorization: `Bearer ${membership.token}` },
    });
    const party = await snapshot.json() as { playback: { track: { videoId: string } } };
    assert.equal(party.playback.track.videoId, "video-1");
  } finally {
    socket.close();
  }
});

test("Render listener validates party join bodies", async () => {
  const response = await fetch(`${base}/api/parties`, {
    method: "POST",
    headers: { "content-type": "application/json" },
    body: JSON.stringify({ displayName: "Missing identity" }),
  });
  assert.equal(response.status, 422);
});
