import { create } from 'zustand';
import { config } from '@/config';
import { ytAuthSnapshot } from '@/extension/useYtAuth';
import { ServerClock } from './clock';
import { cleanCode, CODE_LENGTH, sanitizeServerUrl } from './invite';
import {
  EMPTY_PLAYBACK,
  EMPTY_QUEUE,
  memberOf,
  playbackOf,
  queueOf,
  snapshotOf,
  type JoinRequest,
  type PartyActivity,
  type PartyMember,
  type PartyMembership,
  type PartyPlayback,
  type PartyPreview,
  type PartyQueue,
  type PartyTrack,
} from './models';

export const DEFAULT_SERVER = sanitizeServerUrl(config.partyServerUrl) ?? '';
export const RENDER_FALLBACK_SERVER = sanitizeServerUrl(config.partyFallbackUrl) ?? '';
export const MAX_UPCOMING = 25;
const PING_INTERVAL_MS = 15_000;
const REPORT_INTERVAL_MS = 10_000;
const KICK_BLOCK_MS = 24 * 60 * 60 * 1000;
const ACTIVITY_LIMIT = 100;
const CHECK_AFTER_FAILURES = 3;
const UNREACHABLE = 'Couldn’t reach the party server.';

export type Connection = 'offline' | 'connecting' | 'live';

export interface PartyState {
  code: string | null;
  you: PartyMember | null;
  members: PartyMember[];
  maxMembers: number;
  hostOnlyControl: boolean;
  playback: PartyPlayback;
  queue: PartyQueue;
  connection: Connection;
  clockSynced: boolean;
  roundTripMs: number;
  error: string | null;
  activity: PartyActivity[];
  awaitingStart: boolean;
}

const IDLE: PartyState = {
  code: null,
  you: null,
  members: [],
  maxMembers: 5,
  hostOnlyControl: false,
  playback: EMPTY_PLAYBACK,
  queue: EMPTY_QUEUE,
  connection: 'offline',
  clockSynced: false,
  roundTripMs: 0,
  error: null,
  activity: [],
  awaitingStart: false,
};

export const useParty = create<PartyState>()(() => IDLE);

export function controlsLocked(state: PartyState = useParty.getState()): boolean {
  return !!state.code && state.hostOnlyControl && state.you?.isHost !== true;
}

export class PartyError extends Error {
  constructor(
    readonly code: string,
    message: string,
    readonly status?: number,
  ) {
    super(message);
  }
}

const SETTINGS_KEY = 'daze:party';
const SESSION_KEY = 'daze:party-session';

interface Settings {
  customServer: string;
  nickname: string;
}

export function partySettings(): Settings {
  try {
    return { customServer: '', nickname: '', ...(JSON.parse(localStorage.getItem(SETTINGS_KEY) ?? '{}') as Partial<Settings>) };
  } catch {
    return { customServer: '', nickname: '' };
  }
}

export function savePartySettings(change: Partial<Settings>): void {
  localStorage.setItem(SETTINGS_KEY, JSON.stringify({ ...partySettings(), ...change }));
}

export function idleServer(): string {
  return sanitizeServerUrl(partySettings().customServer) ?? DEFAULT_SERVER;
}

export function partyServerCandidates(primaryServer = idleServer()): string[] {
  return [...new Set([primaryServer, DEFAULT_SERVER, RENDER_FALLBACK_SERVER]
    .map((server) => sanitizeServerUrl(server))
    .filter((server): server is string => Boolean(server)))];
}

let token: string | null = null;
let server: string | null = null;
export const clock = new ServerClock();

function deviceId(): string {
  let id = localStorage.getItem('daze:deviceId');
  if (!id) {
    id = crypto.randomUUID();
    localStorage.setItem('daze:deviceId', id);
  }
  return id;
}

async function sha256(value: string): Promise<string> {
  const bytes = new Uint8Array(await crypto.subtle.digest('SHA-256', new TextEncoder().encode(value)));
  return [...bytes].map((b) => b.toString(16).padStart(2, '0')).join('');
}

async function identity(): Promise<Omit<JoinRequest, 'maxMembers' | 'autoplayEnabled'>> {
  const auth = ytAuthSnapshot();
  const active = auth.signedIn ? auth.active : null;
  if (!active) throw new PartyError('not_signed_in', 'Sign in to YouTube Music to listen together.');
  const name = partySettings().nickname.trim() || active.name;
  return {
    userId: (await sha256(`${active.authUser}:${active.id}`)).slice(0, 32),
    deviceId: deviceId(),
    displayName: name,
    avatarUrl: active.avatarUrl?.startsWith('http') ? active.avatarUrl : null,
  };
}

async function errorOf(response: Response): Promise<PartyError> {
  const body = (await response.json().catch(() => null)) as { error?: string; message?: string } | null;
  return new PartyError(
    body?.error || `http_${response.status}`,
    body?.message || (response.status === 422 ? 'This account can’t be used to jam.' : `The party server said ${response.status}.`),
    response.status,
  );
}

async function request<T>(url: string, init: RequestInit = {}): Promise<T> {
  let response: Response;
  try {
    response = await fetch(url, { ...init, headers: { 'Content-Type': 'application/json', ...init.headers } });
  } catch {
    throw new PartyError('unreachable', UNREACHABLE);
  }
  if (!response.ok) throw await errorOf(response);
  return (await response.json()) as T;
}

function mayRetryOnServer(error: unknown, allowMissing: boolean): boolean {
  if (!(error instanceof PartyError)) return false;
  return error.status === undefined || error.status >= 500 || (allowMissing && error.status === 404);
}

export async function requestWithFallback<T>(
  servers: string[],
  path: string,
  init: RequestInit,
  allowMissing = false,
): Promise<{ server: string; value: T }> {
  let lastError: unknown;
  for (let index = 0; index < servers.length; index++) {
    const server = servers[index];
    if (!server) continue;
    try {
      return { server, value: await request<T>(`${server}${path}`, init) };
    } catch (error) {
      lastError = error;
      if (index === servers.length - 1 || !mayRetryOnServer(error, allowMissing)) throw error;
    }
  }
  throw lastError ?? new PartyError('unreachable', UNREACHABLE);
}

function adoptMembership(base: string, membership: PartyMembership): string {
  token = membership.token;
  server = base;
  sessionStorage.setItem(SESSION_KEY, JSON.stringify({ code: membership.code, token, server }));
  clock.reset();
  const party = snapshotOf(membership.party);
  useParty.setState({
    ...IDLE,
    code: membership.code,
    you: memberOf(membership.you),
    members: party.members,
    maxMembers: party.maxMembers,
    hostOnlyControl: party.hostOnlyControl,
    playback: party.playback,
    queue: party.queue,
    connection: 'connecting',
    activity: useParty.getState().activity,
  });
  connect();
  return membership.code;
}

export async function createParty(options: { maxMembers?: number; autoplayEnabled: boolean }): Promise<string> {
  if (useParty.getState().code) await leaveParty();
  try {
    const { server: base, value: membership } = await requestWithFallback<PartyMembership>(partyServerCandidates(), '/api/parties', {
      method: 'POST',
      body: JSON.stringify({ ...(await identity()), maxMembers: options.maxMembers ?? 5, autoplayEnabled: options.autoplayEnabled }),
    });
    return adoptMembership(base, membership);
  } catch (error) {
    useParty.setState({ error: messageOf(error) });
    throw error;
  }
}

export async function joinParty(rawCode: string, serverUrl?: string | null): Promise<string> {
  const code = cleanCode(rawCode);
  if (!code) throw new PartyError('bad_code', `A party code is ${CODE_LENGTH} letters or digits.`);
  refuseIfRecentlyKicked(code);
  const candidates = serverUrl
    ? [sanitizeServerUrl(serverUrl) ?? idleServer()]
    : partyServerCandidates();
  const current = useParty.getState();
  if (current.code === code && server === candidates[0]) return code;
  try {
    const { server: base, value: membership } = await requestWithFallback<PartyMembership>(candidates, `/api/parties/${code}/join`, {
      method: 'POST',
      body: JSON.stringify(await identity()),
    }, true);
    const previous = current.code && token && server ? { code: current.code, token, server } : null;
    disconnect();
    if (previous) void releaseSlot(previous.server, previous.code, previous.token);
    return adoptMembership(base, membership);
  } catch (error) {
    useParty.setState({ error: messageOf(error) });
    throw error;
  }
}

export async function previewParty(rawCode: string, serverUrl?: string | null): Promise<PartyPreview> {
  const code = cleanCode(rawCode);
  if (!code) throw new PartyError('bad_code', `A party code is ${CODE_LENGTH} letters or digits.`);
  refuseIfRecentlyKicked(code);
  const candidates = serverUrl
    ? [sanitizeServerUrl(serverUrl) ?? idleServer()]
    : partyServerCandidates();
  try {
    return (await requestWithFallback<PartyPreview>(candidates, `/api/parties/${code}/preview`, {}, true)).value;
  } catch (error) {
    if (error instanceof PartyError && error.code === 'http_404') {
      return { code, hostName: '', memberCount: 0, maxMembers: 5, isFull: false, members: [] };
    }
    throw error;
  }
}

function releaseSlot(base: string, code: string, held: string): Promise<void> {
  return fetch(`${base}/api/parties/${code}/leave`, { method: 'POST', headers: { Authorization: `Bearer ${held}` } })
    .then(() => undefined)
    .catch(() => undefined);
}

export async function leaveParty(): Promise<void> {
  const { code } = useParty.getState();
  const held = token;
  const base = server;
  disconnect();
  token = null;
  server = null;
  sessionStorage.removeItem(SESSION_KEY);
  clock.reset();
  useParty.setState({ ...IDLE, activity: useParty.getState().activity });
  if (code && held && base) await releaseSlot(base, code, held);
}

export function resumeSession(): void {
  if (useParty.getState().code) return;
  try {
    const saved = JSON.parse(sessionStorage.getItem(SESSION_KEY) ?? 'null') as { code: string; token: string; server: string } | null;
    if (!saved?.code || !saved.token || !saved.server) return;
    token = saved.token;
    server = saved.server;
    useParty.setState({ ...IDLE, code: saved.code, connection: 'connecting' });
    connect();
  } catch {
    sessionStorage.removeItem(SESSION_KEY);
  }
}

export function partyServer(): string | null {
  return server;
}

const KICKS_KEY = 'daze:party-kicked';

function recentKicks(): Record<string, number> {
  try {
    const all = JSON.parse(localStorage.getItem(KICKS_KEY) ?? '{}') as Record<string, number>;
    return Object.fromEntries(Object.entries(all).filter(([, until]) => until > Date.now()));
  } catch {
    return {};
  }
}

function recordKick(code: string): void {
  localStorage.setItem(KICKS_KEY, JSON.stringify({ ...recentKicks(), [code]: Date.now() + KICK_BLOCK_MS }));
}

function refuseIfRecentlyKicked(code: string): void {
  if (recentKicks()[code]) throw new PartyError('kicked', 'You were removed from this party. You can rejoin tomorrow.');
}

let socket: WebSocket | null = null;

function send(frame: Record<string, unknown>): void {
  if (socket?.readyState === WebSocket.OPEN) socket.send(JSON.stringify(frame));
}

function control(action: string, body: Record<string, unknown> = {}): void {
  send({ type: 'control', action, ...body });
}

export const party = {
  play: (positionMs?: number) => control('play', positionMs !== undefined ? { positionMs: Math.round(positionMs) } : {}),
  pause: (positionMs?: number) => control('pause', positionMs !== undefined ? { positionMs: Math.round(positionMs) } : {}),
  seek: (positionMs: number) => control('seek', { positionMs: Math.round(positionMs) }),
  next: () => control('next'),
  previous: () => control('previous'),
  setTrack: (track: PartyTrack, positionMs = 0, isPlaying = true) =>
    control('setTrack', { track, positionMs: Math.round(positionMs), isPlaying }),
  setQueue: (queue: PartyTrack[], index: number) => control('setQueue', { queue, queueIndex: index }),
  queueAdd: (tracks: PartyTrack[], playNext = false) => control('queueAdd', { tracks, playNext }),
  queueRemove: (videoId: string) => control('queueRemove', { videoId }),
  queueClear: () => control('queueClear'),
  queueMove: (fromIndex: number, toIndex: number, videoId?: string) =>
    control('queueMove', { fromIndex, toIndex, ...(videoId && { videoId }) }),
  setMaxMembers: (maxMembers: number) => control('setMaxMembers', { maxMembers }),
  kick: (memberId: string) => control('kick', { memberId }),
  setAutoplay: (enabled: boolean) => control('setAutoplay', { enabled }),
  setHostOnlyControl: (enabled: boolean) => control('setHostOnlyControl', { enabled }),
};

export function partyPositionMs(): number | null {
  const { playback } = useParty.getState();
  const track = playback.track;
  if (!track) return null;
  if (!playback.isPlaying) return playback.positionMs;
  const serverNow = clock.serverNowMs();
  if (serverNow === null) return playback.effectivePositionMs;
  const position = playback.positionMs + Math.max(0, serverNow - playback.anchorMs);
  return track.durationMs ? Math.min(position, track.durationMs) : position;
}

export function msUntilStart(): number {
  const { playback } = useParty.getState();
  if (!playback.isPlaying) return 0;
  const serverNow = clock.serverNowMs();
  return serverNow === null ? 0 : Math.max(0, playback.anchorMs - serverNow);
}

let loopId = 0;
let timers: ReturnType<typeof setTimeout>[] = [];

function clearTimers() {
  timers.forEach(clearTimeout);
  timers = [];
}

function disconnect(): void {
  loopId++;
  clearTimers();
  const s = socket;
  socket = null;
  if (s && s.readyState <= WebSocket.OPEN) s.close(1000, 'left');
}

function connect(): void {
  disconnect();
  const id = ++loopId;
  let backoff = 1000;
  let failures = 0;

  const open = () => {
    const { code } = useParty.getState();
    if (id !== loopId || !code || !token || !server) return;
    useParty.setState({ connection: 'connecting' });
    const ws = new WebSocket(`${server.replace(/^http/, 'ws')}/ws/parties/${code}`, ['daze.v1', `daze.token.${token}`]);
    socket = ws;
    let opened = false;
    ws.onopen = () => {
      if (id !== loopId) return;
      opened = true;
      failures = 0;
      backoff = 1000;
      useParty.setState({ connection: 'live', error: null });
      for (let i = 0; i < 4; i++) timers.push(setTimeout(ping, i * 300));
      timers.push(setInterval(ping, PING_INTERVAL_MS) as unknown as ReturnType<typeof setTimeout>);
      timers.push(setInterval(report, REPORT_INTERVAL_MS) as unknown as ReturnType<typeof setTimeout>);
    };
    ws.onmessage = (event) => {
      if (id === loopId) onFrame(String(event.data));
    };
    ws.onclose = () => {
      if (id !== loopId || socket !== ws) return;
      socket = null;
      clearTimers();
      clock.reset();
      useParty.setState({ connection: 'connecting', clockSynced: false });
      if (!opened && ++failures >= CHECK_AFTER_FAILURES) {
        failures = 0;
        void checkMembership();
      }
      const wait = backoff / 2 + Math.random() * (backoff + 1);
      backoff = Math.min(backoff * 2, 30_000);
      timers.push(setTimeout(open, wait));
    };
  };
  open();
}

async function checkMembership(): Promise<void> {
  const { code } = useParty.getState();
  if (!code || !token || !server) return;
  try {
    const response = await fetch(`${server}/api/parties/${code}`, { headers: { Authorization: `Bearer ${token}` } });
    if (response.status === 401 || response.status === 404) {
      const why = await errorOf(response);
      await leaveParty();
      useParty.setState({ error: why.status === 404 ? 'That party has ended.' : why.message });
    }
  } catch {
  }
}

function ping(): void {
  send({ type: 'ping', clientMs: clock.nowMs() });
}

function report(): void {
  const position = partyPositionMs();
  if (position === null) return;
  send({ type: 'report', positionMs: Math.round(position), isPlaying: useParty.getState().playback.isPlaying });
}

function recordActivity(entry: PartyActivity): void {
  useParty.setState((s) => ({ activity: [entry, ...s.activity].slice(0, ACTIVITY_LIMIT) }));
}

function onFrame(text: string): void {
  const received = clock.nowMs();
  let frame: Record<string, unknown>;
  try {
    frame = JSON.parse(text) as Record<string, unknown>;
  } catch {
    return;
  }
  const state = useParty.getState();
  switch (frame.type) {
    case 'welcome': {
      if (!frame.party) return;
      const party = snapshotOf(frame.party as never);
      useParty.setState({
        code: party.code || state.code,
        you: frame.you ? memberOf(frame.you as never) : state.you,
        members: party.members,
        maxMembers: party.maxMembers,
        hostOnlyControl: party.hostOnlyControl,
        playback: party.playback,
        queue: party.queue,
        connection: 'live',
        error: null,
      });
      break;
    }
    case 'pong': {
      const sentAt = Number(frame.clientMs);
      const serverMs = Number(frame.serverMs);
      if (!Number.isFinite(sentAt) || !Number.isFinite(serverMs)) return;
      clock.record(sentAt, serverMs, received);
      useParty.setState({ clockSynced: clock.synced, roundTripMs: clock.roundTripMs });
      break;
    }
    case 'state': {
      const playback = playbackOf(frame.playback as never);
      if (playback.seq < state.playback.seq) return;
      useParty.setState({ playback });
      if (playback.queueSeq !== useParty.getState().queue.seq) send({ type: 'syncQueue' });
      break;
    }
    case 'queue': {
      const queue = queueOf(frame.queue as never);
      if (queue.seq < state.queue.seq) return;
      useParty.setState({ queue });
      break;
    }
    case 'members': {
      const members = ((frame.members as unknown[]) ?? []).map((m) => memberOf(m as never));
      const maxMembers = typeof frame.maxMembers === 'number' ? frame.maxMembers : state.maxMembers;
      const hostOnlyControl = typeof frame.hostOnlyControl === 'boolean' ? frame.hostOnlyControl : state.hostOnlyControl;
      const you = (state.you && members.find((m) => m.memberId === state.you!.memberId)) ?? state.you;
      useParty.setState({ members, maxMembers, hostOnlyControl, you });
      break;
    }
    case 'activity': {
      const action = typeof frame.action === 'string' ? frame.action : null;
      const by = typeof frame.by === 'string' && frame.by ? frame.by : null;
      if (!action || !by) return;
      recordActivity({ action, by, atMs: typeof frame.atMs === 'number' ? frame.atMs : Date.now(), detail: String(frame.detail ?? '') });
      break;
    }
    case 'error': {
      const reason = String(frame.error ?? '');
      useParty.setState({ error: typeof frame.message === 'string' ? frame.message : reason });
      if (reason === 'bad_token' || reason === 'no_such_party') void leaveParty();
      break;
    }
    case 'bye': {
      if (frame.reason === 'kicked' && state.code) recordKick(state.code);
      const kicked = frame.reason === 'kicked';
      void leaveParty().then(() => kicked && useParty.setState({ error: 'The host removed you from the party.' }));
      break;
    }
  }
}

export function messageOf(error: unknown): string {
  return error instanceof PartyError ? error.message : UNREACHABLE;
}

export const QUEUE_EMPTY = EMPTY_QUEUE;
