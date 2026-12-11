import { useQuery } from '@tanstack/react-query';
import { useSyncExternalStore } from 'react';
import { create } from 'zustand';
import { persist } from 'zustand/middleware';
import { useSpotifySignedIn } from '@/extension/useSpotifyAuth';
import { usePlayer } from '@/state/player';
import { fetchCanvas } from './api';
import { useCommunityCanvas } from '@/data/communityCanvas';

export const useSpotifySettings = create<{ canvas: boolean; setCanvas: (on: boolean) => void }>()(
  persist((set) => ({ canvas: true, setCanvas: (canvas) => set({ canvas }) }), { name: 'daze:spotify', version: 1 }),
);

const reducedMotion = typeof matchMedia === 'function' ? matchMedia('(prefers-reduced-motion: reduce)') : null;
export function useReducedMotion(): boolean {
  return useSyncExternalStore(
    (onChange) => {
      reducedMotion?.addEventListener('change', onChange);
      return () => reducedMotion?.removeEventListener('change', onChange);
    },
    () => reducedMotion?.matches ?? false,
  );
}

export function metered(): boolean {
  const connection = (navigator as Navigator & { connection?: { saveData?: boolean; type?: string } }).connection;
  return !!connection?.saveData || connection?.type === 'cellular';
}

export function useCanvas(): string | null {
  const signedIn = useSpotifySignedIn();
  const enabled = useSpotifySettings((s) => s.canvas);
  const still = useReducedMotion();
  const track = usePlayer((s) => s.nowPlaying);
  const community = useCommunityCanvas(
    'song',
    track?.videoId,
    enabled && !still && !metered(),
    track?.title ?? '',
    track?.artist ?? '',
  );
  const allowed = signedIn && enabled && !still && !metered();
  const query = useQuery({
    queryKey: ['spotify', 'data', 'canvas', track?.videoId ?? ''],
    queryFn: () => fetchCanvas(track!),
    enabled: allowed && !!track?.title,
    staleTime: Infinity,
    gcTime: 30 * 60_000,
    retry: false,
  });
  return community ?? (allowed && track ? (query.data ?? null) : null);
}
