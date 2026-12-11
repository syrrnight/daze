import { useParams } from 'react-router';
import { PageHeader } from '@/components/PageHeader';
import { EmptyState, NeedsExtension, stateStyles } from '@/components/music/States';
import { useYouTubeReady } from '@/data/music/queries';
import { usePlayer } from '@/state/player';

export default function SongLinkPage() {
  const id = useParams().id ?? '';
  const { ready, missing } = useYouTubeReady();
  const nowPlaying = usePlayer((s) => s.nowPlaying);
  const error = usePlayer((s) => s.error);
  const playVideo = usePlayer((s) => s.playVideo);
  if (!/^[A-Za-z0-9_-]{11}$/.test(id)) return <EmptyState title="Invalid song link" />;
  if (missing) return <NeedsExtension what="this song" />;
  const current = nowPlaying?.videoId === id ? nowPlaying : null;
  return (
    <>
      <PageHeader title={current?.title || 'Shared song'} />
      <div className={stateStyles.state}>
        {current?.artist && <p className={stateStyles.detail}>{current.artist}</p>}
        <p className={stateStyles.detail}>Play this song in daze. Playback controls and lyrics appear in the player.</p>
        <button className={stateStyles.button} disabled={!ready} onClick={() => void playVideo(id)}>
          {ready ? 'Play song' : 'Connecting to the extension…'}
        </button>
        {current && error && <p role="alert" className={stateStyles.detail}>{error}</p>}
      </div>
    </>
  );
}
