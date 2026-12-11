import { canvasTargetFromLink } from "../../canvas/targets.mjs";
export { canvasTarget, canvasTargetFromLink, canvasAsset } from "../../canvas/targets.mjs";

export const MAX_CANVAS_BYTES = 10 * 1024 * 1024;
const REPO_CONTENTS = "https://api.github.com/repos/syrrnight/daze/contents/core/canvas/";

export function videoIdFromLink(link: string): string | null {
  const target = canvasTargetFromLink(link);
  return target?.kind === "song" ? target.id : null;
}

export function isMp4(bytes: Uint8Array): boolean {
  return bytes.length > 12 && String.fromCharCode(...bytes.subarray(4, 8)) === "ftyp";
}

export async function samePasscode(given: string, expected: string): Promise<boolean> {
  const encoder = new TextEncoder();
  const givenBytes = encoder.encode(given);
  const expectedBytes = encoder.encode(expected);
  if (expectedBytes.length === 0 || givenBytes.length > 1024 || expectedBytes.length > 1024) return false;

  const digest = async (bytes: Uint8Array) => new Uint8Array(await crypto.subtle.digest("SHA-256", bytes));
  const [a, b] = await Promise.all([digest(givenBytes), digest(expectedBytes)]);
  const subtle = crypto.subtle as SubtleCrypto & { timingSafeEqual?: (a: ArrayBuffer | ArrayBufferView, b: ArrayBuffer | ArrayBufferView) => boolean };
  if (subtle.timingSafeEqual) return subtle.timingSafeEqual(a, b);

  let difference = 0;
  for (let i = 0; i < a.length; i++) difference |= a[i] ^ b[i];
  return difference === 0;
}

export function canvasKey(title: string, artist: string): string {
  const clean = (value: string) => value.trim().replace(/\s+/g, " ").toLowerCase();
  return `${clean(title)}|${clean(artist).replace(/ - topic$/i, "")}`;
}

function base64(bytes: Uint8Array): string {
  let binary = "";
  for (let i = 0; i < bytes.length; i += 0x8000) binary += String.fromCharCode(...bytes.subarray(i, i + 0x8000));
  return btoa(binary);
}

function githubHeaders(token: string): Record<string, string> {
  return { authorization: `Bearer ${token}`, accept: "application/vnd.github+json", "user-agent": "daze-canvas-upload" };
}

async function existingFile(path: string, token: string, fetcher: typeof fetch): Promise<{ sha?: string; status: number }> {
  const response = await fetcher(`${REPO_CONTENTS}${path}`, { headers: githubHeaders(token) });
  if (response.status === 404) return { status: 404 };
  if (!response.ok) return { status: response.status };
  const file = await response.json() as { sha?: unknown };
  return { status: response.status, ...(typeof file.sha === "string" ? { sha: file.sha } : {}) };
}

export async function commitCanvas(asset: string, bytes: Uint8Array, token: string, allowReplace: boolean, fetcher: typeof fetch = fetch): Promise<{ status: number; message?: string }> {
  const previous = await existingFile(`${asset}.mp4`, token, fetcher);
  if (previous.status !== 404 && (previous.status < 200 || previous.status >= 300)) return { status: previous.status };
  if (previous.sha && !allowReplace) return { status: 409 };
  const response = await fetcher(`${REPO_CONTENTS}${asset}.mp4`, {
    method: "PUT",
    headers: { ...githubHeaders(token), "content-type": "application/json" },
    body: JSON.stringify({
      message: `${previous.sha ? "Replace" : "Add"} daze Canvas ${asset}`,
      content: base64(bytes),
      branch: "main",
      ...(previous.sha ? { sha: previous.sha } : {}),
    }),
  });
  if (response.ok) return { status: response.status };
  const body = await response.json().catch(() => ({})) as { message?: unknown };
  return { status: response.status, ...(typeof body.message === "string" ? { message: body.message.slice(0, 300) } : {}) };
}

function decodeIndex(content: string): Record<string, string> {
  try {
    const parsed = JSON.parse(new TextDecoder().decode(Uint8Array.from(atob(content.replace(/\s/g, "")), (char) => char.charCodeAt(0)))) as unknown;
    if (!parsed || typeof parsed !== "object" || Array.isArray(parsed)) return {};
    return Object.fromEntries(Object.entries(parsed).filter((entry): entry is [string, string] =>
      typeof entry[1] === "string" && /^[A-Za-z0-9_-]{11}$/.test(entry[1])));
  } catch { return {}; }
}

export async function shareCanvas(title: string, artist: string, id: string, token: string, fetcher: typeof fetch = fetch): Promise<boolean> {
  if (!title.trim() || !artist.trim()) return false;
  const path = `${REPO_CONTENTS}index.json`;
  for (let attempt = 0; attempt < 3; attempt++) {
    const previous = await fetcher(path, { headers: githubHeaders(token) });
    let sha: string | undefined;
    let index: Record<string, string> = {};
    if (previous.ok) {
      const file = await previous.json() as { sha?: unknown; content?: unknown };
      if (typeof file.sha === "string") sha = file.sha;
      if (typeof file.content === "string") index = decodeIndex(file.content);
    } else if (previous.status !== 404) return false;
    index[canvasKey(title, artist)] = id;
    const response = await fetcher(path, {
      method: "PUT",
      headers: { ...githubHeaders(token), "content-type": "application/json" },
      body: JSON.stringify({
        message: `Index daze Canvas ${id}`,
        content: base64(new TextEncoder().encode(`${JSON.stringify(index, null, 2)}\n`)),
        branch: "main",
        ...(sha ? { sha } : {}),
      }),
    });
    if (response.ok) return true;
    if (response.status !== 409 && response.status !== 422) return false;
  }
  return false;
}
