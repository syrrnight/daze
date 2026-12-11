const ID = /^[A-Za-z0-9_-]{1,200}$/;

export function canvasTarget(kind, id) {
  if (typeof id !== "string" || !ID.test(id)) return null;
  if (kind === "song" && id.length === 11) return { kind, id };
  if (kind === "album" && id.startsWith("MPREb_")) return { kind, id };
  if (kind === "artist" && id.startsWith("UC") && id.length >= 10) return { kind, id };
  if (kind === "playlist" && id !== "VL") return { kind, id: id.replace(/^VL/, "") };
  return null;
}

export function canvasTargetFromLink(value) {
  if (typeof value !== "string") return null;
  const text = value.trim();
  if (/^[A-Za-z0-9_-]{11}$/.test(text)) return canvasTarget("song", text);
  let url;
  try { url = new URL(text); } catch { return null; }
  if (url.username || url.password || url.port) return null;
  const parts = url.pathname.split("/").slice(1);
  if ((url.protocol === "https:" && url.hostname === "daze.icu" && parts[0] === "open")
      || (url.protocol === "daze:" && url.hostname === "open")) {
    if (url.protocol === "https:") parts.shift();
    return parts.length === 2 ? canvasTarget(parts[0], parts[1]) : null;
  }
  if (url.protocol !== "https:") return null;
  const host = url.hostname.replace(/^www\./, "");
  if (host === "youtu.be" && parts.length === 1) return canvasTarget("song", parts[0]);
  if (!["music.youtube.com", "youtube.com", "m.youtube.com"].includes(host)) return null;
  if (url.pathname === "/watch") return canvasTarget("song", url.searchParams.get("v"));
  if (url.pathname === "/playlist") return canvasTarget("playlist", url.searchParams.get("list"));
  if (parts.length === 2 && parts[0] === "channel") return canvasTarget("artist", parts[1]);
  if (parts.length === 2 && parts[0] === "browse") return canvasTarget(parts[1].startsWith("MPREb_") ? "album" : "artist", parts[1]);
  return null;
}

export function canvasAsset(target) {
  const valid = canvasTarget(target?.kind, target?.id);
  return valid ? `${valid.kind === "song" ? "" : `${valid.kind}/`}${valid.id}` : null;
}
