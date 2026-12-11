import { test } from "node:test";
import assert from "node:assert/strict";
import { handleCanvasUpload, type CanvasUploadEnv } from "../src/canvas-route.ts";

const ID = "9qnqYL0eNNI";
const mp4 = new Uint8Array([0, 0, 0, 24, 0x66, 0x74, 0x79, 0x70, 0x69, 0x73, 0x6f, 0x6d, 0, 0]);
const contentsUrl = "https://api.github.com/repos/syrrnight/daze/contents/core/canvas/";

function request(bytes = mp4, link = `https://music.youtube.com/watch?v=${ID}`, options: { rights?: boolean; passcode?: string; title?: string; artist?: string; origin?: string } = {}): Request {
  const form = new FormData();
  form.set("link", link);
  form.set("rights", options.rights === false ? "no" : "yes");
  form.set("title", options.title ?? "Falling Down");
  form.set("artist", options.artist ?? "Lil Peep");
  if (options.passcode) form.set("passcode", options.passcode);
  form.set("video", new File([bytes], "canvas.mp4", { type: "video/mp4" }));
  return new Request("https://worker.test/canvas", {
    method: "POST",
    body: form,
    headers: options.origin ? { origin: options.origin } : undefined,
  });
}

function encode(bytes: Uint8Array): string {
  return btoa(String.fromCharCode(...bytes));
}

function decode(content: string): Uint8Array {
  return Uint8Array.from(atob(content), (char) => char.charCodeAt(0));
}

function env(options: { passcode?: string; allowed?: boolean } = {}) {
  const files = new Map<string, { sha: string; content: string }>();
  let serial = 0;
  const githubFetch: typeof fetch = async (input, init) => {
    const key = String(input).startsWith(contentsUrl) ? String(input).slice(contentsUrl.length) : "";
    if (!key) return Response.json({ message: "unexpected URL" }, { status: 404 });
    const current = files.get(key);
    if (init?.method === "PUT") {
      const body = JSON.parse(String(init.body ?? "{}")) as { sha?: string; content?: string };
      if (current && body.sha !== current.sha) return Response.json({ message: "sha conflict" }, { status: 409 });
      if (!current && body.sha) return Response.json({ message: "file missing" }, { status: 409 });
      const sha = `sha-${++serial}`;
      files.set(key, { sha, content: String(body.content ?? "") });
      return Response.json({ content: { sha } }, { status: current ? 200 : 201 });
    }
    return current
      ? Response.json({ sha: current.sha, content: current.content, encoding: "base64" })
      : Response.json({ message: "not found" }, { status: 404 });
  };
  const state = {
    CANVAS_GITHUB_TOKEN: "test-token",
    CANVAS_PASSCODE: options.passcode,
    CANVAS_LIMIT: { limit: async () => ({ success: options.allowed !== false }) },
    files,
    githubFetch,
  };
  return state as unknown as CanvasUploadEnv & typeof state;
}

test("public upload commits an MP4, indexes the song, and returns scoped CORS headers", async () => {
  const state = env();
  const response = await handleCanvasUpload(request(mp4, undefined, { origin: "https://canvas.daze.icu" }), state, state.githubFetch);
  assert.equal(response.status, 200);
  assert.equal(response.headers.get("access-control-allow-origin"), "https://canvas.daze.icu");
  assert.equal(response.headers.get("vary"), "Origin");
  assert.deepEqual(await response.json(), { ok: true, id: ID, kind: "song", replaced: false, indexed: true });
  assert.deepEqual(decode(state.files.get(`${ID}.mp4`)!.content), mp4);
  assert.deepEqual(JSON.parse(new TextDecoder().decode(decode(state.files.get("index.json")!.content))), { "falling down|lil peep": ID });
});

test("browser uploads from unlisted origins are rejected before GitHub writes", async () => {
  const state = env();
  let fetches = 0;
  const fetcher: typeof fetch = async () => { fetches++; return Response.json({}); };
  const response = await handleCanvasUpload(request(mp4, undefined, { origin: "https://attacker.example" }), state, fetcher);
  assert.equal(response.status, 403);
  assert.equal(response.headers.has("access-control-allow-origin"), false);
  assert.equal(fetches, 0);
});

test("song submissions require title and artist for discovery indexing", async () => {
  const state = env();
  const response = await handleCanvasUpload(request(mp4, undefined, { title: "", artist: "" }), state, state.githubFetch);
  assert.equal(response.status, 400);
  assert.equal(state.files.size, 0);
});

test("a submission cannot replace an existing canvas without the maintainer code", async () => {
  const state = env({ passcode: "maintainer" });
  assert.equal((await handleCanvasUpload(request(), state, state.githubFetch)).status, 200);
  const replacementBytes = new Uint8Array([...mp4, 1]);
  const duplicate = await handleCanvasUpload(request(replacementBytes, undefined, { passcode: "wrong" }), state, state.githubFetch);
  assert.equal(duplicate.status, 200);
  assert.deepEqual(await duplicate.json(), { ok: true, id: ID, kind: "song", replaced: false, existing: true, indexed: true });
  assert.deepEqual(decode(state.files.get(`${ID}.mp4`)!.content), mp4);

  const replacement = await handleCanvasUpload(request(replacementBytes, undefined, { passcode: "maintainer" }), state, state.githubFetch);
  assert.equal(replacement.status, 200);
  assert.equal((await replacement.json() as { replaced: boolean }).replaced, true);
  assert.deepEqual(decode(state.files.get(`${ID}.mp4`)!.content), replacementBytes);
});

test("upload route enforces rights confirmation and MP4 validation", async () => {
  const state = env();
  assert.equal((await handleCanvasUpload(request(mp4, undefined, { rights: false }), state, state.githubFetch)).status, 400);
  assert.equal((await handleCanvasUpload(request(new TextEncoder().encode("not a video")), state, state.githubFetch)).status, 415);
});

test("malformed targets cannot reach GitHub", async () => {
  const state = env();
  const response = await handleCanvasUpload(request(mp4, "https://daze.icu/open/playlist/../../secret"), state, state.githubFetch);
  assert.equal(response.status, 400);
  assert.equal(state.files.size, 0);
});

test("artist, album and playlist uploads use separate static paths", async () => {
  const cases = [["artist", "UC123456789"], ["album", "MPREb_test"], ["playlist", "PL123"]];
  for (const [kind, id] of cases) {
    const state = env();
    const response = await handleCanvasUpload(request(mp4, `https://daze.icu/open/${kind}/${id}`), state, state.githubFetch);
    assert.equal(response.status, 200);
    assert.ok(state.files.has(`${kind}/${id}.mp4`));
    assert.equal((await response.json() as { indexed: boolean }).indexed, false);
  }
});

test("upload route applies its IP rate limit", async () => {
  const state = env({ allowed: false });
  assert.equal((await handleCanvasUpload(request(), state, state.githubFetch)).status, 429);
});

test("chunked uploads cannot bypass the video size cap", async () => {
  const oversized = new Request("https://worker.test/canvas", {
    method: "POST",
    body: new Uint8Array(11 * 1024 * 1024),
    headers: { "content-type": "multipart/form-data; boundary=test" },
  });
  assert.equal(oversized.headers.has("content-length"), false);
  const state = env();
  assert.equal((await handleCanvasUpload(oversized, state, state.githubFetch)).status, 413);
  assert.equal(state.files.size, 0);
});

test("GitHub write failures do not report a successful submission", async () => {
  const state = env();
  const failed: typeof fetch = async () => Response.json({ message: "permission denied" }, { status: 403 });
  const response = await handleCanvasUpload(request(), state, failed);
  assert.equal(response.status, 502);
  assert.match(String((await response.json() as { error: string }).error), /could not be saved/);
});

test("a saved song Canvas can be indexed by retry after an index outage", async () => {
  const state = env();
  const indexUnavailable: typeof fetch = async (input, init) => {
    if (String(input).endsWith("/index.json")) throw new Error("network unavailable");
    return state.githubFetch(input, init);
  };

  const first = await handleCanvasUpload(request(), state, indexUnavailable);
  assert.equal(first.status, 200);
  assert.deepEqual(await first.json(), { ok: true, id: ID, kind: "song", replaced: false, indexed: false });
  assert.ok(state.files.has(`${ID}.mp4`));

  const retry = await handleCanvasUpload(request(), state, state.githubFetch);
  assert.equal(retry.status, 200);
  assert.deepEqual(await retry.json(), { ok: true, id: ID, kind: "song", replaced: false, existing: true, indexed: true });
  assert.ok(state.files.has("index.json"));
});

test("uploads are disabled until a repository token is configured", async () => {
  const state = env() as CanvasUploadEnv & { githubFetch: typeof fetch };
  state.CANVAS_GITHUB_TOKEN = undefined;
  assert.equal((await handleCanvasUpload(request(), state, state.githubFetch)).status, 503);
});
