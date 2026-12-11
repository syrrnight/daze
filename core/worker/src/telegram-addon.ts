interface Env {
  DB: D1Database;
  MEDIA_BUCKET: R2Bucket;
  BOT_TOKEN: string;
  WEBHOOK_SECRET: string;
  ADDON_TOKEN: string;
  TELEGRAM_ALLOWED_USER_IDS: string;
  PUBLIC_BASE_URL?: string;
}

interface TelegramFile {
  file_id: string;
  file_unique_id?: string;
  file_name?: string;
  mime_type?: string;
  title?: string;
  performer?: string;
  album?: string;
  duration?: number;
  file_size?: number;
  thumbnail?: { file_id: string };
  thumb?: { file_id: string };
}

interface TelegramMessage {
  message_id: number;
  from?: { id: number };
  chat: { id: number; type: string };
  text?: string;
  caption?: string;
  audio?: TelegramFile;
  voice?: TelegramFile;
  video?: TelegramFile;
  video_note?: TelegramFile;
  document?: TelegramFile;
}

interface TelegramUpdate {
  update_id: number;
  message?: TelegramMessage;
}

interface TelegramItem {
  id: string;
  file_id: string;
  file_unique_id: string;
  file_size: number;
  thumbnail_file_id: string | null;
  title: string;
  artist: string;
  album: string;
  caption: string;
  file_name: string;
  mime_type: string;
  media_type: "audio" | "video";
  duration: number;
  added_at: number;
}

interface TelegramFileInfo {
  ok: boolean;
  result?: {
    file_id: string;
    file_unique_id?: string;
    file_size?: number;
    file_path?: string;
  };
}

interface ByteRange {
  start: number;
  end: number;
}

const MAX_WEBHOOK_BYTES = 256 * 1024;
const TELEGRAM_HOSTED_DOWNLOAD_LIMIT = 20 * 1024 * 1024;
const MAX_SEARCH_LENGTH = 256;
const MAX_TOKEN_LENGTH = 128;

class HttpError extends Error {
  readonly status: number;

  constructor(status: number, message: string) {
    super(message);
    this.status = status;
  }
}

export default {
  async fetch(request: Request, env: Env): Promise<Response> {
    const url = new URL(request.url);
    if (url.pathname === "/telegram/webhook") {
      return webhook(request, env);
    }
    try {
      return await addon(request, env, url);
    } catch (error) {
      if (error instanceof HttpError) return new Response(error.message, { status: error.status });
      console.error("Telegram add-on request failed", error instanceof Error ? error.message : "unknown error");
      return new Response("The add-on could not complete this request", { status: 500 });
    }
  },
};

async function webhook(request: Request, env: Env): Promise<Response> {
  if (request.method !== "POST") {
    return new Response("Method not allowed", { status: 405, headers: { Allow: "POST" } });
  }
  if (!safeEqual(request.headers.get("X-Telegram-Bot-Api-Secret-Token") ?? "", env.WEBHOOK_SECRET)) {
    return new Response("Not found", { status: 404 });
  }
  let update: TelegramUpdate;
  try {
    update = JSON.parse(await readLimitedBody(request, MAX_WEBHOOK_BYTES)) as TelegramUpdate;
  } catch (error) {
    if (error instanceof HttpError) return new Response(error.message, { status: error.status });
    return new Response("Invalid update", { status: 400 });
  }
  try {
    await handleUpdate(update, env);
    return new Response("ok", { status: 200 });
  } catch (error) {
    console.error("Telegram update could not be saved", error instanceof Error ? error.message : "unknown error");
    return new Response("Temporary storage error", { status: 503, headers: { "Retry-After": "5" } });
  }
}

async function handleUpdate(update: TelegramUpdate, env: Env): Promise<void> {
  const message = update.message;
  if (!message || !message.from || message.chat.type !== "private") return;
  const command = (message.text?.trim().split(/\s+/, 1)[0] ?? "").toLowerCase().split("@", 1)[0];
  if (command === "/id") {
    await sendMessage(env, message.chat.id, `Your Telegram user ID is ${message.from.id}.`);
    return;
  }
  if (!allowedUsers(env).has(String(message.from.id))) return;
  if (command === "/start" || command === "/help") {
    await sendMessage(env, message.chat.id, "Send or forward an audio or video file here. Then search for its title in the daze add-on.");
    return;
  }
  const item = telegramItemFromMessage(message);
  if (!item) return;
  const result = await env.DB.prepare(
    `INSERT INTO telegram_media
      (id, file_id, file_unique_id, file_size, thumbnail_file_id, title, artist, album, caption, file_name, mime_type, media_type, duration, added_at)
     VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
     ON CONFLICT(file_unique_id) DO NOTHING`,
  )
    .bind(
      item.id,
      item.file_id,
      item.file_unique_id,
      item.file_size,
      item.thumbnail_file_id,
      item.title,
      item.artist,
      item.album,
      item.caption,
      item.file_name,
      item.mime_type,
      item.media_type,
      item.duration,
      item.added_at,
    )
    .run();
  if (result.meta.changes > 0) {
    await sendMessage(env, message.chat.id, `Added to daze. Search for “${item.title}” in your daze add-on.`);
  } else {
    await sendMessage(env, message.chat.id, "That file is already in your daze library.");
  }
}

export function telegramItemFromMessage(message: TelegramMessage, now = Date.now()): TelegramItem | null {
  let file: TelegramFile | undefined;
  let mediaType: "audio" | "video" = "audio";
  if (message.audio) file = message.audio;
  else if (message.voice) file = message.voice;
  else if (message.video) {
    file = message.video;
    mediaType = "video";
  } else if (message.video_note) {
    file = message.video_note;
    mediaType = "video";
  } else if (message.document) {
    file = message.document;
    const mime = (file.mime_type ?? "").toLowerCase();
    const name = (file.file_name ?? "").toLowerCase();
    if (mime.startsWith("video/") || /\.(mp4|m4v|mov|mkv|webm|avi)$/.test(name)) mediaType = "video";
    else if (!mime.startsWith("audio/") && !/\.(mp3|m4a|aac|flac|ogg|opus|wav|wma|aiff)$/.test(name)) return null;
  }
  if (!file?.file_id || !file.file_unique_id) return null;
  if ((file.mime_type ?? "").toLowerCase().startsWith("video/")) mediaType = "video";
  const fileName = file.file_name ?? "";
  const extension = fileName.includes(".") ? fileName.slice(fileName.lastIndexOf(".") + 1).toLowerCase() : "";
  const title = file.title || message.caption || (fileName ? fileName.replace(/\.[^.]+$/, "") : "") || (mediaType === "video" ? "Telegram video" : "Telegram audio");
  return {
    id: crypto.randomUUID(),
    file_id: file.file_id,
    file_unique_id: file.file_unique_id,
    file_size: Math.max(0, file.file_size ?? 0),
    thumbnail_file_id: file.thumbnail?.file_id ?? file.thumb?.file_id ?? null,
    title,
    artist: file.performer || "Telegram",
    album: file.album ?? "",
    caption: message.caption ?? "",
    file_name: fileName,
    mime_type: file.mime_type || guessedMime(extension, mediaType),
    media_type: mediaType,
    duration: Math.max(0, file.duration ?? 0),
    added_at: now,
  };
}

async function addon(request: Request, env: Env, url: URL): Promise<Response> {
  if (request.method !== "GET" && request.method !== "HEAD") {
    return new Response("Method not allowed", { status: 405, headers: { Allow: "GET, HEAD" } });
  }
  if (!validAddonToken(env.ADDON_TOKEN) || env.ADDON_TOKEN.length > MAX_TOKEN_LENGTH) {
    return new Response("Add-on is not configured", { status: 503 });
  }
  const prefix = `/${env.ADDON_TOKEN}`;
  if (!url.pathname.startsWith(`${prefix}/`)) return new Response("Not found", { status: 404 });
  const route = url.pathname.slice(prefix.length);
  if (route === "/manifest.json") {
    return json({ id: "daze-telegram", name: "daze Telegram", version: "1.0.0", resources: ["search", "stream"] });
  }
  if (route === "/search") return search(request, url, env);
  const match = /^\/(stream|media|artwork)\/([A-Za-z0-9-]{1,80})$/.exec(route);
  if (!match) return new Response("Not found", { status: 404 });
  const [, kind, id] = match;
  if (kind === "stream") {
    const item = await findItem(env, id);
    if (!item) return new Response("Not found", { status: 404 });
    const base = (env.PUBLIC_BASE_URL || url.origin).replace(/\/$/, "");
    return json({
      url: `${base}${prefix}/media/${encodeURIComponent(item.id)}`,
      mediaType: item.media_type,
      mimeType: item.mime_type,
      format: extensionOf(item.file_name),
      duration: item.duration,
    });
  }
  return media(request, env, id, kind === "artwork");
}

async function search(request: Request, url: URL, env: Env): Promise<Response> {
  const query = (url.searchParams.get("q") ?? "").trim();
  if (query.length > MAX_SEARCH_LENGTH) return new Response("Search query is too long", { status: 414 });
  if (!query) return json({ tracks: [], total: 0 });
  const statement = telegramSearchStatement(query);
  let prepared = env.DB.prepare(statement.sql);
  if (statement.pattern !== null) prepared = prepared.bind(statement.pattern);
  const result = await prepared
    .all<Omit<TelegramItem, "file_id" | "file_unique_id" | "file_size" | "caption" | "added_at">>();
  const tracks = result.results.map((item) => ({
    id: item.id,
    title: item.title,
    artist: item.artist,
    album: item.album,
    duration: item.duration,
    mediaType: item.media_type,
    mimeType: item.mime_type,
    format: extensionOf(item.file_name),
    ...(item.media_type === "audio" && (item.mime_type === "audio/flac" || extensionOf(item.file_name) === "flac")
      ? { audioQuality: "LOSSLESS" }
      : {}),
    ...(item.thumbnail_file_id
      ? { artworkURL: `${(env.PUBLIC_BASE_URL || url.origin).replace(/\/$/, "")}/${env.ADDON_TOKEN}/artwork/${encodeURIComponent(item.id)}` }
      : {}),
  }));
  return json({ tracks, total: tracks.length });
}

export function telegramSearchStatement(query: string): { sql: string; pattern: string | null } {
  const recent = query === "*";
  const where = recent
    ? ""
    : "WHERE lower(title || ' ' || artist || ' ' || album || ' ' || caption || ' ' || file_name) LIKE ? ESCAPE '!'";
  const pattern = recent ? null : `%${query.toLowerCase().replace(/[!%_]/g, "!$&")}%`;
  return {
    sql: `SELECT id, title, artist, album, file_name, mime_type, media_type, duration, thumbnail_file_id
          FROM telegram_media ${where} ORDER BY added_at DESC LIMIT 50`,
    pattern,
  };
}

async function media(request: Request, env: Env, id: string, artwork: boolean): Promise<Response> {
  const item = await findItem(env, id);
  if (!item) return new Response("Not found", { status: 404 });
  const fileId = artwork ? item.thumbnail_file_id : item.file_id;
  if (!fileId) return new Response("Artwork not found", { status: 404 });
  const key = artwork ? `telegram/${item.id}/artwork` : `telegram/${item.id}`;
  const mime = artwork ? "image/jpeg" : item.mime_type || "application/octet-stream";
  let object = await env.MEDIA_BUCKET.head(key);
  if (!object && request.method === "HEAD") {
    const headers = new Headers({ "Content-Type": mime, "Accept-Ranges": "bytes", "Cache-Control": "private, max-age=3600" });
    if (item.file_size > 0) headers.set("Content-Length", String(item.file_size));
    return new Response(null, { status: 200, headers });
  }
  if (!object) object = await cacheTelegramFile(env, fileId, key, mime, artwork ? 0 : item.file_size);
  if (request.method === "HEAD") {
    const headers = mediaHeaders(object, mime);
    return new Response(null, { status: 200, headers });
  }
  const size = object.size;
  const rangeHeader = request.headers.get("Range");
  let status = 200;
  let bodyObject: R2ObjectBody | null;
  const headers = mediaHeaders(object, mime);
  if (rangeHeader) {
    const range = parseByteRange(rangeHeader, size);
    if (!range) {
      headers.set("Content-Range", `bytes */${size}`);
      return new Response(null, { status: 416, headers });
    }
    try {
      bodyObject = await env.MEDIA_BUCKET.get(key, { range: { offset: range.start, length: range.end - range.start + 1 } });
    } catch {
      bodyObject = null;
    }
    if (!bodyObject) return new Response(null, { status: 416, headers: { "Content-Range": `bytes */${size}`, "Accept-Ranges": "bytes" } });
    status = 206;
    headers.set("Content-Range", `bytes ${range.start}-${range.end}/${size}`);
    headers.set("Content-Length", String(range.end - range.start + 1));
  } else {
    bodyObject = await env.MEDIA_BUCKET.get(key);
    if (!bodyObject) return new Response("Media not found", { status: 404 });
    headers.set("Content-Length", String(size));
  }
  return new Response(bodyObject.body, { status, headers });
}

async function cacheTelegramFile(env: Env, fileId: string, key: string, mime: string, expectedSize: number): Promise<R2Object> {
  if (expectedSize > TELEGRAM_HOSTED_DOWNLOAD_LIMIT) {
    throw new HttpError(413, "This file exceeds Telegram's hosted download limit. Use the self-hosted add-on with a local Telegram Bot API server for large files.");
  }
  const metadata = await telegramApi<TelegramFileInfo>(env, "getFile", { file_id: fileId });
  const filePath = metadata.result?.file_path;
  const fileSize = metadata.result?.file_size ?? expectedSize;
  if (!metadata.ok || !filePath) throw new HttpError(502, "Telegram could not prepare this file.");
  if (fileSize > TELEGRAM_HOSTED_DOWNLOAD_LIMIT) {
    throw new HttpError(413, "This file exceeds Telegram's hosted download limit. Use the self-hosted add-on with a local Telegram Bot API server for large files.");
  }
  const safePath = telegramFilePath(filePath);
  const downloaded = await fetch(`https://api.telegram.org/file/bot${env.BOT_TOKEN}/${safePath}`);
  if (!downloaded.ok || !downloaded.body) throw new HttpError(502, "Telegram file download failed.");
  const length = Number(downloaded.headers.get("Content-Length") ?? fileSize ?? 0);
  if (length > TELEGRAM_HOSTED_DOWNLOAD_LIMIT) {
    await downloaded.body.cancel();
    throw new HttpError(413, "This file exceeds Telegram's hosted download limit.");
  }
  let received = 0;
  const cappedBody = downloaded.body.pipeThrough(new TransformStream<Uint8Array, Uint8Array>({
    transform(chunk, controller) {
      received += chunk.byteLength;
      if (received > TELEGRAM_HOSTED_DOWNLOAD_LIMIT) {
        throw new HttpError(413, "This file exceeds Telegram's hosted download limit.");
      }
      controller.enqueue(chunk);
    },
  }));
  await env.MEDIA_BUCKET.put(key, cappedBody, {
    httpMetadata: { contentType: mime },
    customMetadata: { source: "telegram" },
  });
  const stored = await env.MEDIA_BUCKET.head(key);
  if (!stored) throw new HttpError(502, "Media cache write could not be verified.");
  return stored;
}

async function findItem(env: Env, id: string): Promise<TelegramItem | null> {
  return env.DB.prepare("SELECT * FROM telegram_media WHERE id = ? LIMIT 1")
    .bind(id)
    .first<TelegramItem>();
}

async function telegramApi<T>(env: Env, method: string, values: Record<string, string>): Promise<T> {
  const response = await fetch(`https://api.telegram.org/bot${env.BOT_TOKEN}/${method}`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(values),
  });
  if (!response.ok) throw new HttpError(502, "Telegram API request failed.");
  return (await response.json()) as T;
}

async function sendMessage(env: Env, chatId: number, text: string): Promise<void> {
  try {
    await telegramApi(env, "sendMessage", { chat_id: String(chatId), text });
  } catch {
    // A failed confirmation should not make Telegram redeliver an already-saved item.
  }
}

function allowedUsers(env: Env): Set<string> {
  return new Set(env.TELEGRAM_ALLOWED_USER_IDS.split(",").map((id) => id.trim()).filter(Boolean));
}

export function parseByteRange(header: string, size: number): ByteRange | null {
  if (size <= 0 || !header.startsWith("bytes=") || header.includes(",")) return null;
  const match = /^bytes=(\d*)-(\d*)$/.exec(header.trim());
  if (!match || (!match[1] && !match[2])) return null;
  if (!match[1]) {
    const suffix = Number(match[2]);
    if (!Number.isSafeInteger(suffix) || suffix <= 0) return null;
    const length = Math.min(suffix, size);
    return { start: size - length, end: size - 1 };
  }
  const start = Number(match[1]);
  const end = match[2] ? Number(match[2]) : size - 1;
  if (!Number.isSafeInteger(start) || !Number.isSafeInteger(end) || start < 0 || start >= size || end < start) return null;
  return { start, end: Math.min(end, size - 1) };
}

async function readLimitedBody(request: Request, limit: number): Promise<string> {
  const declared = Number(request.headers.get("Content-Length") ?? 0);
  if (declared > limit) throw new HttpError(413, "Request body too large");
  if (!request.body) return "";
  const reader = request.body.getReader();
  const chunks: Uint8Array[] = [];
  let total = 0;
  while (true) {
    const { done, value } = await reader.read();
    if (done) break;
    total += value.byteLength;
    if (total > limit) {
      await reader.cancel();
      throw new HttpError(413, "Request body too large");
    }
    chunks.push(value);
  }
  const bytes = new Uint8Array(total);
  let offset = 0;
  for (const chunk of chunks) {
    bytes.set(chunk, offset);
    offset += chunk.byteLength;
  }
  return new TextDecoder().decode(bytes);
}

function telegramFilePath(path: string): string {
  if (!path || path.includes("\\") || path.includes("\0")) throw new HttpError(502, "Telegram returned an invalid file path.");
  const parts = path.split("/");
  if (parts.some((part) => !part || part === "." || part === "..")) throw new HttpError(502, "Telegram returned an invalid file path.");
  return parts.map(encodeURIComponent).join("/");
}

function safeEqual(value: string, expected: string): boolean {
  if (!expected || value.length !== expected.length) return false;
  let difference = 0;
  for (let index = 0; index < value.length; index += 1) difference |= value.charCodeAt(index) ^ expected.charCodeAt(index);
  return difference === 0;
}

function validAddonToken(token: string): boolean {
  return /^[A-Za-z0-9_-]{24,128}$/.test(token);
}

function guessedMime(extension: string, mediaType: "audio" | "video"): string {
  const known: Record<string, string> = {
    flac: "audio/flac", mp3: "audio/mpeg", m4a: "audio/mp4", aac: "audio/aac", ogg: "audio/ogg", opus: "audio/ogg", wav: "audio/wav",
    mp4: "video/mp4", m4v: "video/mp4", mov: "video/quicktime", mkv: "video/x-matroska", webm: "video/webm", avi: "video/x-msvideo",
  };
  return known[extension] ?? `${mediaType}/octet-stream`;
}

function extensionOf(name: string): string {
  const index = name.lastIndexOf(".");
  return index >= 0 ? name.slice(index + 1).toLowerCase() : "";
}

function mediaHeaders(object: R2Object, mime: string): Headers {
  const headers = new Headers({
    "Content-Type": mime || object.httpMetadata?.contentType || "application/octet-stream",
    "Accept-Ranges": "bytes",
    "Cache-Control": "private, max-age=3600",
  });
  if (object.httpEtag) headers.set("ETag", object.httpEtag);
  return headers;
}

function json(value: unknown): Response {
  return new Response(JSON.stringify(value), {
    headers: { "Content-Type": "application/json; charset=utf-8", "Cache-Control": "no-store" },
  });
}
