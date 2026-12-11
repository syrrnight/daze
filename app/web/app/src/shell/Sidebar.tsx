import { ArrowLeft, BookOpenText, GripVertical, ListMusic, Settings } from 'lucide-react';
import { MdOutlineExtension } from 'react-icons/md';
import { PrefetchLink, PrefetchNavLink } from '@/components/PrefetchLink';
import { LogoMark } from '@/components/icons/LogoMark';
import {
  AlbumsIcon,
  AllPlaylistsIcon,
  ArtistsIcon,
  HomeIcon,
  MadeForYouIcon,
  NewIcon,
  RecentlyAddedIcon,
  SearchIcon,
  SongsIcon,
  type NavIconProps,
} from '@/components/icons/NavIcons';
import { hrefFor } from '@/components/music/links';
import { LIBRARY_SECTIONS, type LibrarySection } from '@/data/music/library';
import { useLibraryPlaylists, useSignedIn } from '@/data/music/queries';
import { useSpotifyPlaylists } from '@/data/spotify/queries';
import { useExtensionUpdate } from '@/extension/useExtensionUpdate';
import { useSpotifySignedIn } from '@/extension/useSpotifyAuth';
import { useUi } from '@/state/ui';
import { AccountButton } from './AccountButton';

interface NavItem {
  id: string;
  to: string;
  label: string;
  Icon: (props: NavIconProps) => React.ReactNode;
}

const PRIMARY: NavItem[] = [
  { id: 'search', to: '/search', label: 'Search', Icon: SearchIcon },
  { id: 'home', to: '/home', label: 'Home', Icon: HomeIcon },
  { id: 'new', to: '/new', label: 'New', Icon: NewIcon },
];

const LIBRARY_ICONS: Record<Exclude<LibrarySection, 'playlists'>, NavItem['Icon']> = {
  recent: RecentlyAddedIcon,
  artists: ArtistsIcon,
  albums: AlbumsIcon,
  songs: SongsIcon,
  'made-for-you': MadeForYouIcon,
};

const LIBRARY: NavItem[] = (Object.keys(LIBRARY_ICONS) as (keyof typeof LIBRARY_ICONS)[]).map((section) => ({
  id: `library-${section}`,
  to: `/library/${section}`,
  label: LIBRARY_SECTIONS[section].title,
  Icon: LIBRARY_ICONS[section],
}));

const item =
  'group flex h-9 items-center gap-2 mb-0.5 p-1 rounded-nav type-body-reduced text-primary hover:bg-quinary aria-[current=page]:bg-nav-selected';
const icon = 'inline-grid size-6 flex-none place-items-center text-primary';
const navLabel = 'min-w-0 truncate';
const sectionHeader = 'mt-4 px-2 py-1 type-callout-emphasized text-secondary';
const list = 'flex flex-col';

function NavList({ items, group, onNavigate }: { items: NavItem[]; group: string; onNavigate: () => void }) {
  const editMode = useUi((s) => s.layoutEditMode);
  const order = useUi((s) => s.navigationOrder[group] ?? []);
  const move = useUi((s) => s.moveNavigationItem);
  const orderedItems = [...items].sort((a, b) => {
    const aIndex = order.indexOf(a.id);
    const bIndex = order.indexOf(b.id);
    return (aIndex < 0 ? Number.MAX_SAFE_INTEGER : aIndex) - (bIndex < 0 ? Number.MAX_SAFE_INTEGER : bIndex);
  });
  const drop = (event: React.DragEvent<HTMLElement>, beforeId?: string) => {
    event.preventDefault();
    const id = event.dataTransfer.getData('application/x-daze-navigation');
    if (id) move(group, id, beforeId);
  };
  return (
    <ul className={list} onDragOver={editMode ? (event) => event.preventDefault() : undefined} onDrop={editMode ? (event) => drop(event) : undefined}>
      {orderedItems.map(({ id, to, label, Icon }) => (
        <li
          key={id}
          draggable={editMode}
          onDragStart={editMode ? (event) => {
            event.dataTransfer.effectAllowed = 'move';
            event.dataTransfer.setData('application/x-daze-navigation', id);
          } : undefined}
          onDragOver={editMode ? (event) => event.preventDefault() : undefined}
          onDrop={editMode ? (event) => {
            event.stopPropagation();
            drop(event, id);
          } : undefined}
          className={editMode ? 'cursor-grab active:cursor-grabbing' : undefined}
        >
          <PrefetchNavLink to={to} className={item} onClick={onNavigate}>
            <Icon size={24} className={icon} />
            <span className={navLabel}>{label}</span>
            {editMode && <GripVertical size={14} className="ml-auto flex-none text-tertiary" aria-hidden="true" />}
          </PrefetchNavLink>
        </li>
      ))}
    </ul>
  );
}

function LibraryNav({ onNavigate }: { onNavigate: () => void }) {
  const playlists = useLibraryPlaylists();
  return (
    <>
      <h2 className={sectionHeader}>Library</h2>
      <NavList items={LIBRARY} group="library" onNavigate={onNavigate} />
      <h2 className={sectionHeader}>Playlists</h2>
      <NavList
        group="playlists"
        onNavigate={onNavigate}
        items={[
          { id: 'all-playlists', to: '/library/playlists', label: LIBRARY_SECTIONS.playlists.title, Icon: AllPlaylistsIcon },
          ...(playlists.data ?? []).map((playlist) => ({
            id: `playlist-${playlist.id}`,
            to: hrefFor(playlist) ?? '/library/playlists',
            label: playlist.title,
            Icon: ((props: NavIconProps) => <span className={props.className}><ListMusic size={17} strokeWidth={1.8} /></span>) as NavItem['Icon'],
          })),
        ]}
      />
    </>
  );
}

function SpotifyNav({ onNavigate }: { onNavigate: () => void }) {
  const playlists = useSpotifyPlaylists();
  const items: NavItem[] = [
    { id: 'spotify-playlists', to: '/spotify', label: 'All Spotify Playlists', Icon: AllPlaylistsIcon },
    ...(playlists.data ?? []).map((playlist) => ({
      id: `spotify-${playlist.id}`,
      to: `/spotify/playlist/${encodeURIComponent(playlist.id)}`,
      label: playlist.name,
      Icon: ((props: NavIconProps) => <span className={props.className}><ListMusic size={17} strokeWidth={1.8} /></span>) as NavItem['Icon'],
    })),
  ];
  return (
    <>
      <h2 className={sectionHeader}>Spotify</h2>
      <NavList items={items} group="spotify" onNavigate={onNavigate} />
    </>
  );
}

export function Sidebar() {
  const drawerOpen = useUi((s) => s.drawerOpen);
  const setDrawerOpen = useUi((s) => s.setDrawerOpen);
  const update = useExtensionUpdate();
  const signedIn = useSignedIn();
  const spotifySignedIn = useSpotifySignedIn();
  const close = () => setDrawerOpen(false);

  return (
    <>
      <nav
        className="absolute inset-y-0 left-0 z-(--z-web-chrome) flex w-(--web-navigation-width) flex-col glass-material max-sm:w-[min(300px,82vw)] max-sm:-translate-x-full max-sm:shadow-glass max-sm:transition-transform max-sm:duration-(--duration-panel) max-sm:ease-panel max-sm:data-[open=true]:translate-none"
        data-open={drawerOpen}
        aria-label="Main"
      >
        <div className="mt-2 ml-2 flex h-18 items-center px-5">
          <PrefetchLink to="/home" className="inline-flex items-center gap-2 rounded-[6px]" aria-label="daze, Home" onClick={close}>
            <LogoMark size={22} className="text-primary" />
            <span className="type-[700_19px/24px] tracking-[-0.01em]">daze</span>
          </PrefetchLink>
        </div>
        <div className="min-h-0 flex-1 overflow-y-auto pr-3 pl-5 [scrollbar-width:none]">
          <NavList items={PRIMARY} group="primary" onNavigate={close} />
          {signedIn && <LibraryNav onNavigate={close} />}
          {spotifySignedIn && <SpotifyNav onNavigate={close} />}
        </div>
        <div className="flex flex-col gap-2 pt-3 pr-3 pb-5 pl-5">
          <a href="https://daze.icu" className={item}>
            <span className={icon}>
              <ArrowLeft size={18} strokeWidth={1.9} />
            </span>
            <span className={navLabel}>Back to daze.icu</span>
          </a>
          <PrefetchNavLink to="/guide" className={item} onClick={close}>
            <span className={icon}>
              <BookOpenText size={18} strokeWidth={1.9} />
            </span>
            <span className={navLabel}>Guide</span>
          </PrefetchNavLink>
          <PrefetchNavLink to="/extension" className={item} onClick={close}>
            <span className={icon}>
              <MdOutlineExtension size={18} />
            </span>
            <span className={navLabel}>daze Extension</span>
            {update.state === 'available' && (
              <span className="ml-auto rounded-[10px] bg-key-bg px-[7px] py-0.5 type-subhead-emphasized text-white" title={`Version ${update.latest.version} is available`}>
                Update
              </span>
            )}
          </PrefetchNavLink>
          <AccountButton />
          <div className="flex items-center justify-end">
            <PrefetchNavLink to="/settings" className="grid size-7 place-items-center rounded-nav text-secondary hover:bg-quinary hover:text-primary aria-[current=page]:bg-quinary aria-[current=page]:text-primary" aria-label="Settings" title="Settings" onClick={close}>
              <Settings size={17} strokeWidth={1.9} />
            </PrefetchNavLink>
          </div>
        </div>
      </nav>
      {drawerOpen && <div className="absolute inset-0 z-[calc(var(--z-web-chrome)-1)] hidden bg-scrim max-sm:block" onClick={close} aria-hidden="true" />}
    </>
  );
}
