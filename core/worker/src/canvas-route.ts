import { MAX_CANVAS_BYTES, canvasKey, canvasTargetFromLink, canvasAsset, commitCanvas, isMp4, samePasscode, shareCanvas } from "./canvas.ts";
import { ALLOWED_ORIGINS } from "./origins.ts";

export interface CanvasUploadEnv {
  CANVAS_GITHUB_TOKEN?: string;
  CANVAS_PASSCODE?: string;
  CANVAS_LIMIT: { limit(input: { key: string }): Promise<{ success: boolean }> };
}

const json = (body: unknown, status = 200, origin: string | null = null) => new Response(JSON.stringify(body), {
  status,
  headers: {
    "content-type": "application/json; charset=utf-8",
    "cache-control": "no-store",
    ...(origin && ALLOWED_ORIGINS.has(origin) ? { "access-control-allow-origin": origin, vary: "Origin" } : {}),
  },
});

async function readUpload(req: Request): Promise<FormData | null> {
  const reader = req.body?.getReader();
  if (!reader) throw new Error("Missing upload body");
  const chunks: Uint8Array<ArrayBuffer>[] = [];
  let size = 0;
  try {
    for (;;) {
      const { value, done } = await reader.read();
      if (done) break;
      size += value.byteLength;
      if (size > MAX_CANVAS_BYTES + 64 * 1024) {
        await reader.cancel();
        return null;
      }
      chunks.push(new Uint8Array(value));
    }
  } finally { reader.releaseLock(); }
  return new Response(new Blob(chunks), { headers: { "content-type": req.headers.get("content-type") ?? "" } }).formData();
}

export async function handleCanvasUpload(req: Request, env: CanvasUploadEnv, fetcher: typeof fetch = fetch): Promise<Response> {
  const origin = req.headers.get("origin");
  const reply = (body: unknown, status = 200) => json(body, status, origin);
  if (origin && !ALLOWED_ORIGINS.has(origin)) return json({ error: "Origin not allowed." }, 403);
  const token = env.CANVAS_GITHUB_TOKEN?.trim();
  if (!token) return reply({ error: "Canvas submissions are not set up yet." }, 503);
  if (!(await env.CANVAS_LIMIT.limit({ key: req.headers.get("cf-connecting-ip") ?? "local" })).success) {
    return reply({ error: "Too many uploads. Wait a minute." }, 429);
  }
  if (Number(req.headers.get("content-length") ?? 0) > MAX_CANVAS_BYTES + 64 * 1024) {
    return reply({ error: "The video is over 10 MB." }, 413);
  }
  let form: FormData | null;
  try { form = await readUpload(req); } catch { return reply({ error: "Send the form from canvas.daze.icu." }, 400); }
  if (!form) return reply({ error: "The video is over 10 MB." }, 413);
  if (String(form.get("rights") ?? "") !== "yes") {
    return reply({ error: "Confirm that you have the right to share this video." }, 400);
  }
  const target = canvasTargetFromLink(String(form.get("link") ?? ""));
  const asset = canvasAsset(target);
  if (!target || !asset) return reply({ error: "Use a daze song, artist, album or playlist link." }, 400);
  const title = String(form.get("title") ?? "").trim().slice(0, 300);
  const artist = String(form.get("artist") ?? "").trim().slice(0, 300);
  if (target.kind === "song" && (!title || !artist)) {
    return reply({ error: "Add the song title and artist so daze can find this Canvas." }, 400);
  }
  const video = form.get("video");
  if (!(video instanceof File)) return reply({ error: "Choose a video." }, 400);
  if (video.size > MAX_CANVAS_BYTES) return reply({ error: "The video is over 10 MB." }, 413);
  const bytes = new Uint8Array(await video.arrayBuffer());
  if (!isMp4(bytes)) return reply({ error: "The video must be an MP4." }, 415);

  const allowReplace = await samePasscode(String(form.get("passcode") ?? ""), env.CANVAS_PASSCODE ?? "");
  let result: { status: number; message?: string };
  try { result = await commitCanvas(asset, bytes, token, allowReplace, fetcher); }
  catch { return reply({ error: "Canvas storage could not be reached. Try again." }, 502); }
  if (result.status === 409) {
    if (target.kind !== "song") return reply({ error: "A community Canvas already exists for this link." }, 409);
    let indexed = false;
    try { indexed = await shareCanvas(title, artist, target.id, token, fetcher); } catch { /* The stored Canvas can be indexed on retry. */ }
    return reply({ ok: true, id: target.id, kind: target.kind, replaced: false, existing: true, indexed });
  }
  if (result.status !== 200 && result.status !== 201) {
    return reply({ error: `The Canvas could not be saved (${result.status}${result.message ? `: ${result.message}` : ""}).` }, 502);
  }
  let indexed = false;
  if (target.kind === "song") {
    try { indexed = await shareCanvas(title, artist, target.id, token, fetcher); } catch { /* The stored Canvas can be indexed on retry. */ }
  }
  return reply({ ok: true, id: target.id, kind: target.kind, replaced: result.status === 200, indexed });
}
