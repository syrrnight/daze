import { ChevronRight, Users } from 'lucide-react';
import { lazy, Suspense, useState, type ComponentType, type DragEvent, type ReactNode } from 'react';
import { MdOutlineExtension } from 'react-icons/md';
import { SiApplemusic, SiDiscord, SiSpotify, SiYoutubemusic } from 'react-icons/si';
import { PageHeader } from '@/components/PageHeader';
import { PrefetchLink } from '@/components/PrefetchLink';
import { useDiscord } from '@/extension/useDiscord';
import { useExtension } from '@/extension/useExtension';
import { useYtAuth } from '@/extension/useYtAuth';
import { useParty } from '@/party/useParty';
import { useHistorySettings } from '@/playback/historyReporting';
import { Select } from '@/components/Select';
import { AUTOMIX_BARS } from '@/playback/automix/choices';
import { CROSSFADE_CHOICES, usePlayer } from '@/state/player';
import { useUi } from '@/state/ui';
import { AppleMusicIntegration, AppleMusicToggles, CanvasToggle, LyricSourcesAccess, SpotifyIntegration, Toggle } from './IntegrationSettings';
import { settingsUi } from './settingsStyles';

const LyricsSettings = lazy(() => import('@/shell/LyricsSettings').then((m) => ({ default: m.LyricsSettings })));

function Glyph({ Icon }: { Icon: ComponentType<{ size?: number }> }) {
  return (
    <span className={settingsUi.integrationIcon} aria-hidden="true">
      <Icon size={15} />
    </span>
  );
}

function LinkRow({ to, icon, title, value }: { to: string; icon?: ReactNode; title: string; value?: string | null }) {
  return (
    <PrefetchLink to={to} className={`${icon ? settingsUi.integration : settingsUi.integrationPlain} ${settingsUi.linkRow}`}>
      {icon}
      <span className={settingsUi.integrationName}>{title}</span>
      <span className={settingsUi.value}>
        {value}
        <ChevronRight size={16} />
      </span>
    </PrefetchLink>
  );
}

function youtubeText(auth: ReturnType<typeof useYtAuth>): string {
  if (auth.state === 'checking') return 'Checking…';
  if (auth.state === 'unavailable') return 'Needs the extension';
  const { browserSignedIn, connected, active } = auth.auth;
  if (!browserSignedIn) return 'Not signed in';
  if (!connected) return 'Disconnected';
  return active ? active.name : 'Signed in';
}

interface SettingsItem {
  id: string;
  label: string;
  category: string;
  content: ReactNode;
}

function LayoutSettingsItem({
  item,
  editMode,
  category,
  onDrop,
  onHide,
  onMove,
  onStep,
  categories,
  canMoveUp,
  canMoveDown,
}: {
  item: SettingsItem;
  editMode: boolean;
  category: string;
  onDrop: (event: DragEvent<HTMLDivElement>, beforeId: string) => void;
  onHide: (id: string) => void;
  onMove: (id: string, category: string) => void;
  onStep: (direction: -1 | 1) => void;
  categories: { id: string; title: string }[];
  canMoveUp: boolean;
  canMoveDown: boolean;
}) {
  if (!editMode) return <>{item.content}</>;
  return (
    <div
      className={settingsUi.layoutItem}
      onDragOver={(event) => event.preventDefault()}
      onDrop={(event) => onDrop(event, item.id)}
      data-layout-category={category}
    >
      <button
        type="button"
        className={settingsUi.layoutHandle}
        draggable
        aria-label={`Move ${item.label}`}
        title={`Drag ${item.label} to reorder or move it to another section`}
        onDragStart={(event) => {
          event.dataTransfer.effectAllowed = 'move';
          event.dataTransfer.setData('application/x-daze-setting', item.id);
        }}
      >
        Drag
      </button>
      <div className="min-w-0">{item.content}</div>
      <div className={settingsUi.layoutActions}>
        <select
          className={settingsUi.layoutMoveSelect}
          aria-label={`Move ${item.label} to section`}
          value={category}
          onChange={(event) => onMove(item.id, event.currentTarget.value)}
        >
          {categories.map((option) => <option key={option.id} value={option.id}>Move to {option.title}</option>)}
        </select>
        <button type="button" className={settingsUi.layoutNudge} aria-label={`Move ${item.label} up`} disabled={!canMoveUp} onClick={() => onStep(-1)}>
          Up
        </button>
        <button type="button" className={settingsUi.layoutNudge} aria-label={`Move ${item.label} down`} disabled={!canMoveDown} onClick={() => onStep(1)}>
          Down
        </button>
        {item.id !== 'appearance-layout-edit' && (
          <button
            type="button"
            className={settingsUi.layoutRemove}
            aria-label={`Remove ${item.label} from this layout`}
            title={`Remove ${item.label} from this layout`}
            onClick={() => onHide(item.id)}
          >
            Remove
          </button>
        )}
      </div>
    </div>
  );
}

export default function SettingsPage() {
  const extension = useExtension();
  const yt = useYtAuth();
  const discord = useDiscord();
  const party = useParty();
  const autoplay = usePlayer((s) => s.autoplay);
  const crossfadeSec = usePlayer((s) => s.crossfadeSec);
  const automix = usePlayer((s) => s.automix);
  const automixBars = usePlayer((s) => s.automixBars);
  const showNerdStats = usePlayer((s) => s.showNerdStats);
  const shareHistory = useHistorySettings((s) => s.share);
  const setShareHistory = useHistorySettings((s) => s.setShare);
  const backgroundMotion = useUi((s) => s.backgroundMotion);
  const setBackgroundMotion = useUi((s) => s.setBackgroundMotion);
  const layoutEditMode = useUi((s) => s.layoutEditMode);
  const setLayoutEditMode = useUi((s) => s.setLayoutEditMode);
  const settingsLayout = useUi((s) => s.settingsLayout);
  const moveSetting = useUi((s) => s.moveSetting);
  const hideSetting = useUi((s) => s.hideSetting);
  const restoreSetting = useUi((s) => s.restoreSetting);
  const resetSettingsLayout = useUi((s) => s.resetSettingsLayout);
  const { setAutoplay, setCrossfade, setAutomix, setAutomixBars, setShowNerdStats } = usePlayer.getState();
  const [lyrics, setLyrics] = useState(false);
  const present = extension.state === 'present';
  const discordText =
    discord.state === 'ready' && discord.discord.connected
      ? discord.discord.enabled
        ? 'On'
        : 'Off'
      : discord.state === 'ready' && discord.discord.available
        ? 'Not connected'
        : null;

  const items: SettingsItem[] = [
    {
      id: 'account-youtube',
      label: 'YouTube Music',
      category: 'account',
      content: (
        <div className={settingsUi.integration}>
          <Glyph Icon={SiYoutubemusic} />
          <span className={settingsUi.integrationName}>YouTube Music</span>
          <span className={settingsUi.value}>{youtubeText(yt)}</span>
        </div>
      ),
    },
    {
      id: 'account-spotify',
      label: 'Spotify',
      category: 'account',
      content: (
        <div className={settingsUi.integration}>
          <Glyph Icon={SiSpotify} />
          <span className={settingsUi.integrationName}>Spotify</span>
          {present ? <SpotifyIntegration /> : <span className={settingsUi.value}>Needs the extension</span>}
        </div>
      ),
    },
    ...(present && discord.state === 'ready' && discord.discord.available
      ? [{
          id: 'account-discord',
          label: 'Discord',
          category: 'account',
          content: <LinkRow to="/settings/discord" icon={<Glyph Icon={SiDiscord} />} title="Discord" value={discordText} />,
        }]
      : []),
    {
      id: 'account-extension',
      label: 'daze Extension',
      category: 'account',
      content: (
        <LinkRow
          to="/extension"
          icon={<Glyph Icon={MdOutlineExtension} />}
          title="daze Extension"
          value={present ? `v${extension.extension.info.version}` : 'Not installed'}
        />
      ),
    },
    {
      id: 'account-share-history',
      label: 'Share Listening Activity to YouTube',
      category: 'account',
      content: (
        <Toggle
          label="Share Listening Activity to YouTube"
          detail={
            present && !extension.extension.info.capabilities.includes('yt.stats')
              ? 'Update the daze extension to share: this version can’t send plays to YouTube.'
              : 'Songs you play here go to your YouTube Music history and shape its recommendations.'
          }
          checked={shareHistory}
          onChange={setShareHistory}
        />
      ),
    },
    { id: 'account-canvas', label: 'Canvas', category: 'account', content: <CanvasToggle /> },
    {
      id: 'appearance-motion',
      label: 'Background Motion',
      category: 'appearance',
      content: (
        <Toggle
          label="Background Motion"
          detail="Animate the color background when your device allows motion."
          checked={backgroundMotion}
          onChange={setBackgroundMotion}
        />
      ),
    },
    {
      id: 'appearance-layout-edit',
      label: 'Arrange interface',
      category: 'appearance',
      content: (
        <Toggle
          label="Arrange interface"
          detail="Turn on to drag settings between sections, change their order, and remove items from this layout."
          checked={layoutEditMode}
          onChange={setLayoutEditMode}
        />
      ),
    },
    {
      id: 'apple-access',
      label: 'Apple Music Extension Access',
      category: 'apple',
      content: (
        <div className={settingsUi.integration}>
          <Glyph Icon={SiApplemusic} />
          <span className={settingsUi.integrationName}>Extension Access</span>
          {present ? <AppleMusicIntegration /> : <span className={settingsUi.value}>Needs the extension</span>}
        </div>
      ),
    },
    { id: 'apple-toggles', label: 'Apple Music settings', category: 'apple', content: <AppleMusicToggles /> },
    {
      id: 'apple-note',
      label: 'Apple Music information',
      category: 'apple',
      content: <p className={settingsUi.footer}>From Apple Music’s public pages. No Apple Music account or sign-in needed.</p>,
    },
    {
      id: 'listen-together',
      label: 'Listen Together',
      category: 'together',
      content: (
        <LinkRow
          to="/settings/listen-together"
          icon={<Glyph Icon={Users} />}
          title="Listen Together"
          value={party.code ? `In party ${party.code}` : 'Listen in sync with friends'}
        />
      ),
    },
    {
      id: 'playback-autoplay',
      label: 'AutoPlay',
      category: 'playback',
      content: <Toggle label="AutoPlay" detail="When the queue ends, keep playing similar music." checked={autoplay} onChange={setAutoplay} />,
    },
    {
      id: 'playback-crossfade',
      label: 'Crossfade',
      category: 'playback',
      content: (
        <label className={settingsUi.controlRow}>
          <span>Crossfade</span>
          <Select<number | 'automix'>
            label="Crossfade"
            value={automix ? 'automix' : crossfadeSec}
            options={[
              ...CROSSFADE_CHOICES.map((seconds) => ({ value: seconds, label: seconds === 0 ? 'Off' : `${seconds} seconds` })),
              { value: 'automix', label: 'Automix' },
            ]}
            onChange={(value) => (value === 'automix' ? setAutomix(true) : setCrossfade(value))}
          />
        </label>
      ),
    },
    ...(automix
      ? [{
          id: 'playback-blend-length',
          label: 'Blend Length',
          category: 'playback',
          content: (
            <label className={settingsUi.controlRow}>
              <span>Blend Length</span>
              <Select
                label="Blend Length"
                value={automixBars}
                options={AUTOMIX_BARS.map((bars) => ({ value: bars, label: `Up to ${bars} bars` }))}
                onChange={setAutomixBars}
              />
            </label>
          ),
        }]
      : []),
    {
      id: 'playback-nerd-stats',
      label: 'Show Stats for Nerds',
      category: 'playback',
      content: (
        <Toggle
          label="Show Stats for Nerds"
          detail="Codec, bitrate and sample rate under the artist in the full-screen player, and what Automix is doing."
          checked={showNerdStats}
          onChange={setShowNerdStats}
        />
      ),
    },
    ...(automix
      ? [{
          id: 'playback-automix-info',
          label: 'Automix information',
          category: 'playback',
          content: (
            <p className={settingsUi.footer}>
              Automix finds each song’s tempo, key and phrases, then blends on the beat: the next song is time-stretched to match, and
              the bass swaps over halfway. Where it can, it loops a few instrumental bars of each song and ramps the tempo between
              them. Songs it can’t read in time play to the end and crossfade. Based on AutoMix by David Finnegan (AGPL-3.0).
            </p>
          ),
        }]
      : []),
    {
      id: 'lyrics-sources',
      label: 'Lyric Sources',
      category: 'lyrics',
      content: (
        <button className={`${settingsUi.integrationPlain} ${settingsUi.linkRow}`} onClick={() => setLyrics(true)}>
          <span className={settingsUi.integrationName}>Lyric Sources</span>
          <span className={settingsUi.value}>
            Order, sources, syllable timing
            <ChevronRight size={16} />
          </span>
        </button>
      ),
    },
    {
      id: 'lyrics-access',
      label: 'Lyric Sources Access',
      category: 'lyrics',
      content: (
        <div className={settingsUi.integrationPlain}>
          <span className={settingsUi.integrationName}>Lyric Sources Access</span>
          {present ? <LyricSourcesAccess /> : <span className={settingsUi.value}>Needs the extension</span>}
        </div>
      ),
    },
  ];

  const categories = [
    { id: 'account', title: 'Account & Integrations' },
    { id: 'appearance', title: 'Appearance' },
    { id: 'apple', title: 'Apple Music' },
    { id: 'together', title: 'Listen Together' },
    { id: 'playback', title: 'Playback' },
    { id: 'lyrics', title: 'Lyrics' },
  ];
  const orderIndex = new Map(settingsLayout.order.map((id, index) => [id, index]));
  const sortedItems = items
    .map((item, index) => ({ item, index }))
    .sort((a, b) => (orderIndex.get(a.item.id) ?? 1_000_000 + a.index) - (orderIndex.get(b.item.id) ?? 1_000_000 + b.index))
    .map(({ item }) => item);

  function dropSetting(event: DragEvent<HTMLElement>, category: string, beforeId?: string) {
    event.preventDefault();
    event.stopPropagation();
    const id = event.dataTransfer.getData('application/x-daze-setting');
    if (id) moveSetting(id, category, beforeId);
  }

  return (
    <div className={settingsUi.centered}>
      <PageHeader title="Settings" />
      <div className={settingsUi.body}>
        {layoutEditMode && (
          <div className={settingsUi.layoutBar}>
            <span>Arrange mode: drag settings into another section, or remove them from this layout.</span>
            <button type="button" className={settingsUi.layoutReset} onClick={resetSettingsLayout}>
              Restore defaults
            </button>
          </div>
        )}
        {categories.map((category) => {
          const categoryItems = sortedItems.filter(
            (item) =>
              (settingsLayout.categoryById[item.id] ?? item.category) === category.id &&
              !settingsLayout.hidden.includes(item.id),
          );
          return (
            <div key={category.id}>
              <h2 className={settingsUi.sectionHeader}>{category.title}</h2>
              <section
                className={`${settingsUi.group} ${category.id === 'appearance' ? '[&_input:focus-visible]:outline-2 [&_input:focus-visible]:outline-key' : ''} ${layoutEditMode ? settingsUi.layoutDropZone : ''}`}
                onDragOver={layoutEditMode ? (event) => event.preventDefault() : undefined}
                onDrop={layoutEditMode ? (event) => dropSetting(event, category.id) : undefined}
                aria-label={category.title}
              >
                {categoryItems.map((item, index) => (
                  <LayoutSettingsItem
                    key={item.id}
                    item={item}
                    category={category.id}
                    editMode={layoutEditMode}
                    onDrop={(event, beforeId) => dropSetting(event, category.id, beforeId)}
                    onHide={hideSetting}
                    onMove={(id, target) => moveSetting(id, target)}
                    onStep={(direction) => {
                      const beforeId = direction < 0
                        ? categoryItems[index - 1]?.id
                        : categoryItems[index + 2]?.id;
                      moveSetting(item.id, category.id, beforeId);
                    }}
                    categories={categories}
                    canMoveUp={index > 0}
                    canMoveDown={index < categoryItems.length - 1}
                  />
                ))}
              </section>
            </div>
          );
        })}
        {layoutEditMode && settingsLayout.hidden.length > 0 && (
          <section className="mt-5 rounded-[12px] border border-dashed border-key/30 p-3" aria-label="Removed settings">
            <h2 className={settingsUi.sectionHeader}>Removed from this layout</h2>
            <div className="flex flex-wrap gap-2">
              {items.filter((item) => settingsLayout.hidden.includes(item.id)).map((item) => (
                <button
                  key={item.id}
                  type="button"
                  className={settingsUi.layoutRestore}
                  onClick={() => restoreSetting(item.id, settingsLayout.categoryById[item.id] ?? item.category)}
                >
                  Restore {item.label}
                </button>
              ))}
            </div>
          </section>
        )}
      </div>
      {lyrics && (
        <Suspense fallback={null}>
          <LyricsSettings onClose={() => setLyrics(false)} />
        </Suspense>
      )}
    </div>
  );
}
