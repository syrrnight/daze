import { create } from 'zustand';

export type SidePanel = 'up-next' | 'lyrics' | null;

interface SavedSettingsLayout {
  categoryById: Record<string, string>;
  order: string[];
  hidden: string[];
}

interface SavedContentLayout {
  order: string[];
  hidden: string[];
}

interface UiState {
  sidePanel: SidePanel;
  toggleSidePanel: (panel: Exclude<SidePanel, null>) => void;
  closeSidePanel: () => void;
  fullScreen: boolean;
  setFullScreen: (open: boolean) => void;
  drawerOpen: boolean;
  setDrawerOpen: (open: boolean) => void;
  backgroundMotion: boolean;
  setBackgroundMotion: (enabled: boolean) => void;
  installBannerDismissed: boolean;
  dismissInstallBanner: () => void;
  layoutEditMode: boolean;
  setLayoutEditMode: (enabled: boolean) => void;
  settingsLayout: SavedSettingsLayout;
  moveSetting: (id: string, category: string, beforeId?: string) => void;
  hideSetting: (id: string) => void;
  restoreSetting: (id: string, category: string) => void;
  resetSettingsLayout: () => void;
  navigationOrder: Record<string, string[]>;
  moveNavigationItem: (group: string, id: string, beforeId?: string) => void;
  contentLayouts: Record<string, SavedContentLayout>;
  moveContentBlock: (group: string, id: string, beforeId?: string) => void;
  hideContentBlock: (group: string, id: string) => void;
  restoreContentBlock: (group: string, id: string) => void;
  resetContentLayout: (group: string) => void;
}

const BANNER_KEY = 'daze:install-banner-dismissed';
const BACKGROUND_MOTION_KEY = 'daze:background-motion';
const LAYOUT_EDIT_KEY = 'daze:layout-edit-mode';
const SETTINGS_LAYOUT_KEY = 'daze:settings-layout';
const NAVIGATION_ORDER_KEY = 'daze:navigation-order';
const CONTENT_LAYOUT_KEY = 'daze:content-layouts';

function readNavigationOrder(): Record<string, string[]> {
  try {
    const saved = JSON.parse(localStorage.getItem(NAVIGATION_ORDER_KEY) ?? '{}') as Record<string, unknown>;
    return Object.fromEntries(
      Object.entries(saved).flatMap(([group, order]) =>
        Array.isArray(order) ? [[group, order.filter((id): id is string => typeof id === 'string')]] : [],
      ),
    );
  } catch {
    return {};
  }
}

function readContentLayouts(): Record<string, SavedContentLayout> {
  try {
    const saved = JSON.parse(localStorage.getItem(CONTENT_LAYOUT_KEY) ?? '{}') as Record<string, Partial<SavedContentLayout>>;
    return Object.fromEntries(
      Object.entries(saved).map(([group, layout]) => [group, {
        order: Array.isArray(layout.order) ? layout.order.filter((id): id is string => typeof id === 'string') : [],
        hidden: Array.isArray(layout.hidden) ? layout.hidden.filter((id): id is string => typeof id === 'string') : [],
      }]),
    );
  } catch {
    return {};
  }
}

function saveContentLayouts(contentLayouts: Record<string, SavedContentLayout>): void {
  localStorage.setItem(CONTENT_LAYOUT_KEY, JSON.stringify(contentLayouts));
}

function readSettingsLayout(): SavedSettingsLayout {
  try {
    const saved = JSON.parse(localStorage.getItem(SETTINGS_LAYOUT_KEY) ?? '{}') as Partial<SavedSettingsLayout>;
    return {
      categoryById: saved.categoryById && typeof saved.categoryById === 'object' ? saved.categoryById : {},
      order: Array.isArray(saved.order) ? saved.order.filter((id): id is string => typeof id === 'string') : [],
      hidden: Array.isArray(saved.hidden) ? saved.hidden.filter((id): id is string => typeof id === 'string') : [],
    };
  } catch {
    return { categoryById: {}, order: [], hidden: [] };
  }
}

function saveSettingsLayout(settingsLayout: SavedSettingsLayout): void {
  localStorage.setItem(SETTINGS_LAYOUT_KEY, JSON.stringify(settingsLayout));
}

export const useUi = create<UiState>()((set) => ({
  sidePanel: null,
  toggleSidePanel: (panel) => set((s) => ({ sidePanel: s.sidePanel === panel ? null : panel })),
  closeSidePanel: () => set({ sidePanel: null }),
  fullScreen: false,
  setFullScreen: (fullScreen) => set({ fullScreen }),
  drawerOpen: false,
  setDrawerOpen: (drawerOpen) => set({ drawerOpen }),
  backgroundMotion: sessionStorage.getItem(BACKGROUND_MOTION_KEY) !== 'off',
  setBackgroundMotion: (backgroundMotion) => {
    sessionStorage.setItem(BACKGROUND_MOTION_KEY, backgroundMotion ? 'on' : 'off');
    set({ backgroundMotion });
  },
  installBannerDismissed: sessionStorage.getItem(BANNER_KEY) === '1',
  dismissInstallBanner: () => {
    sessionStorage.setItem(BANNER_KEY, '1');
    set({ installBannerDismissed: true });
  },
  layoutEditMode: localStorage.getItem(LAYOUT_EDIT_KEY) === 'on',
  setLayoutEditMode: (layoutEditMode) => {
    localStorage.setItem(LAYOUT_EDIT_KEY, layoutEditMode ? 'on' : 'off');
    set({ layoutEditMode });
  },
  settingsLayout: readSettingsLayout(),
  moveSetting: (id, category, beforeId) => set((state) => {
    if (id === beforeId) return state;
    const order = state.settingsLayout.order.filter((item) => item !== id);
    const before = beforeId ? order.indexOf(beforeId) : -1;
    order.splice(before < 0 ? order.length : before, 0, id);
    const settingsLayout = {
      ...state.settingsLayout,
      categoryById: { ...state.settingsLayout.categoryById, [id]: category },
      order,
    };
    saveSettingsLayout(settingsLayout);
    return { settingsLayout };
  }),
  hideSetting: (id) => set((state) => {
    if (state.settingsLayout.hidden.includes(id)) return state;
    const settingsLayout = { ...state.settingsLayout, hidden: [...state.settingsLayout.hidden, id] };
    saveSettingsLayout(settingsLayout);
    return { settingsLayout };
  }),
  restoreSetting: (id, category) => set((state) => {
    const settingsLayout = {
      ...state.settingsLayout,
      categoryById: { ...state.settingsLayout.categoryById, [id]: category },
      order: [...state.settingsLayout.order.filter((item) => item !== id), id],
      hidden: state.settingsLayout.hidden.filter((item) => item !== id),
    };
    saveSettingsLayout(settingsLayout);
    return { settingsLayout };
  }),
  resetSettingsLayout: () => {
    const settingsLayout = { categoryById: {}, order: [], hidden: [] };
    saveSettingsLayout(settingsLayout);
    set({ settingsLayout });
  },
  navigationOrder: readNavigationOrder(),
  moveNavigationItem: (group, id, beforeId) => set((state) => {
    if (id === beforeId) return state;
    const order = [...(state.navigationOrder[group] ?? [])].filter((item) => item !== id);
    const before = beforeId ? order.indexOf(beforeId) : -1;
    order.splice(before < 0 ? order.length : before, 0, id);
    const navigationOrder = { ...state.navigationOrder, [group]: order };
    localStorage.setItem(NAVIGATION_ORDER_KEY, JSON.stringify(navigationOrder));
    return { navigationOrder };
  }),
  contentLayouts: readContentLayouts(),
  moveContentBlock: (group, id, beforeId) => set((state) => {
    if (id === beforeId) return state;
    const current = state.contentLayouts[group] ?? { order: [], hidden: [] };
    const order = current.order.filter((item) => item !== id);
    const before = beforeId ? order.indexOf(beforeId) : -1;
    order.splice(before < 0 ? order.length : before, 0, id);
    const contentLayouts = { ...state.contentLayouts, [group]: { ...current, order } };
    saveContentLayouts(contentLayouts);
    return { contentLayouts };
  }),
  hideContentBlock: (group, id) => set((state) => {
    const current = state.contentLayouts[group] ?? { order: [], hidden: [] };
    if (current.hidden.includes(id)) return state;
    const contentLayouts = { ...state.contentLayouts, [group]: { ...current, hidden: [...current.hidden, id] } };
    saveContentLayouts(contentLayouts);
    return { contentLayouts };
  }),
  restoreContentBlock: (group, id) => set((state) => {
    const current = state.contentLayouts[group] ?? { order: [], hidden: [] };
    const contentLayouts = {
      ...state.contentLayouts,
      [group]: {
        order: [...current.order.filter((item) => item !== id), id],
        hidden: current.hidden.filter((item) => item !== id),
      },
    };
    saveContentLayouts(contentLayouts);
    return { contentLayouts };
  }),
  resetContentLayout: (group) => set((state) => {
    const contentLayouts = { ...state.contentLayouts };
    delete contentLayouts[group];
    saveContentLayouts(contentLayouts);
    return { contentLayouts };
  }),
}));

if (import.meta.env.DEV) Object.assign(window, { __bcUi: useUi });
