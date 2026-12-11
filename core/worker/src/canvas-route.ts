import { MAX_CANVAS_BYTES, canvasKey, canvasTargetFromLink, canvasAsset, commitCanvas, isMp4, samePasscode, shareCanvas } from "./canvas.ts";

export interface CanvasUploadEnv {
  CANVAS_GITHUB_TOKEN?: string;
  CANVAS_PASSCODE?: string;
  CANVAS_LIMIT: { limit(input: { key: string }): Promise<{ success: boolean }> };
}

const json = (body: unknown, status = 200) => new Response(JSON.stringify(body), {
  status,
  headers: {
    "content-type": "application/json; charset=utf-8",
    "access-control-allow-origin": "*",
    "cache-control": "no-store",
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
  const token = env.CANVAS_GITHUB_TOKEN?.trim();
  if (!token) return json({ error: "Canvas submissions are not set up yet." }, 503);
  if (!(await env.CANVAS_LIMIT.limit({ key: req.headers.get("cf-connecting-ip") ?? "local" })).success) {
    return json({ error: "Too many uploads. Wait a minute." }, 429);
  }
  if (Number(req.headers.get("content-length") ?? 0) > MAX_CANVAS_BYTES + 64 * 1024) {
    return json({ error: "The video is over 10 MB." }, 413);
  }
  let form: FormData | null;
  try { form = await readUpload(req); } catch { return json({ error: "Send the form from canvas.daze.icu." }, 400); }
  if (!form) return json({ error: "The video is over 10 MB." }, 413);
  if (String(form.get("rights") ?? "") !== "yes") {
    return json({ error: "Confirm that you have the right to share this video." }, 400);
  }
  const target = canvasTargetFromLink(String(form.get("link") ?? ""));
  const asset = canvasAsset(target);
  if (!target || !asset) return json({ error: "Use a daze song, artist, album or playlist link." }, 400);
  const video = form.get("video");
  if (!(video instanceof File)) return json({ error: "Choose a video." }, 400);
  if (video.size > MAX_CANVAS_BYTES) return json({ error: "The video is over 10 MB." }, 413);
  const bytes = new Uint8Array(await video.arrayBuffer());
  if (!isMp4(bytes)) return json({ error: "The video must be an MP4." }, 415);

  const title = String(form.get("title") ?? "").trim().slice(0, 300);
  const artist = String(form.get("artist") ?? "").trim().slice(0, 300);
  const allowReplace = samePasscode(String(form.get("passcode") ?? ""), env.CANVAS_PASSCODE ?? "");
  const result = await commitCanvas(asset, bytes, token, allowReplace, fetcher);
  if (result.status === 409) return json({ error: "A community Canvas already exists for this link." }, 409);
  if (result.status !== 200 && result.status !== 201) {
    return json({ error: `The Canvas could not be saved (${result.status}${result.message ? `: ${result.message}` : ""}).` }, 502);
  }
  const indexed = target.kind === "song" && title && artist
    ? await shareCanvas(title, artist, target.id, token, fetcher)
    : false;
  return json({ ok: true, id: target.id, kind: target.kind, replaced: result.status === 200, indexed });
}
