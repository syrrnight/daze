import { useQuery } from '@tanstack/react-query';

type Kind = 'song' | 'album' | 'artist' | 'playlist';
const INDEX_URL = 'https://canvas.daze.icu/index.json';

export function communityCanvasUrl(kind: Kind, id: string): string | null {
  if (!/^[A-Za-z0-9_-]{1,200}$/.test(id)) return null;
  if (kind === 'song' && id.length !== 11) return null;
  if (kind === 'album' && !id.startsWith('MPREb_')) return null;
  if (kind === 'artist' && (!id.startsWith('UC') || id.length < 10)) return null;
  if (kind === 'playlist') id = id.replace(/^VL/, '');
  if (!id) return null;
  return `https://canvas.daze.icu/${kind === 'song' ? '' : `${kind}/`}${id}.mp4`;
}

function songKey(title: string, artist: string): string {
  const clean = (value: string) => value.trim().replace(/\s+/g, ' ').toLowerCase();
  return clean(title) + '|' + clean(artist).replace(/ - topic$/i, '');
}

async function hasCanvas(url: string, get: typeof fetch): Promise<boolean> {
  try {
    const response = await get(url, { method: 'HEAD', signal: AbortSignal.timeout(1500) });
    return response.ok && !response.headers.get('content-type')?.toLowerCase().includes('text/html');
  } catch { return false; }
}

export async function fetchCommunityCanvas(
  kind: Kind,
  id: string,
  get: typeof fetch = fetch,
  title = '',
  artist = '',
): Promise<string | null> {
  const url = communityCanvasUrl(kind, id);
  if (url && await hasCanvas(url, get)) return url;
  if (kind !== 'song' || !title.trim() || !artist.trim()) return null;

  try {
    const response = await get(INDEX_URL, { signal: AbortSignal.timeout(1500) });
    if (!response.ok) return null;
    const index: unknown = await response.json();
    if (!index || typeof index !== 'object' || Array.isArray(index)) return null;
    const id = (index as Record<string, unknown>)[songKey(title, artist)];
    const indexedUrl = communityCanvasUrl('song', typeof id === 'string' ? id : '');
    return indexedUrl && indexedUrl !== url && await hasCanvas(indexedUrl, get) ? indexedUrl : null;
  } catch { return null; }
}

export function useCommunityCanvas(
  kind: Kind,
  id: string | null | undefined,
  enabled: boolean,
  title = '',
  artist = '',
) {
  const query = useQuery({
    queryKey: ['community', 'canvas', kind, id ?? '', title, artist],
    queryFn: () => fetchCommunityCanvas(kind, id ?? '', fetch, title, artist),
    enabled: enabled && (!!id || (kind === 'song' && !!title.trim() && !!artist.trim())),
    staleTime: 30 * 60_000,
    gcTime: 30 * 60_000,
    retry: false,
  });
  return enabled ? query.data ?? null : null;
}
