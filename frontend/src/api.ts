export interface Settings {
  theme: 'system' | 'light' | 'dark'
  download_dir: string
  naming_mode: 'media' | 'fansub'
  transfer_mode: 'move' | 'hardlink' | 'copy'
  preferred_lang: 'chs_jp' | 'chs' | 'cht_jp' | 'any'
  preferred_res: '1080p' | '4k' | '720p' | 'any'
  exclude_batch: boolean
  exclude_specials: boolean
  auto_download: boolean
  poll_interval_min: number
  proxy_mode: 'auto' | 'custom' | 'none'
  custom_proxy: string
  max_concurrent: number
  seed_minutes: number
  seed_ratio: number
  speed_limit_kb: number
  upload_limit_kb: number
  bt_listen_port: number
  bt_max_connections: number
  bt_max_peers: number
  bt_transport: 'both' | 'tcp' | 'utp'
  bt_encryption: 'preferred' | 'required' | 'disabled'
  bt_port_mapping: boolean
  bt_peer_id_prefix: string
  bt_user_agent: string
  file_allocation: 'trunc' | 'none' | 'prealloc'
  notify_on_complete: boolean
  minimize_to_tray: boolean
  auto_start: boolean
  onboarded: boolean
  mikan_mirror: string
  custom_trackers: string
  custom_player_path: string
  low_disk_warn_gb: number
  write_nfo: boolean
  webhook_url: string
  auto_replace_v2: boolean
}

export interface FilterRule {
  use_global: boolean
  include_keywords: string[]
  exclude_keywords: string[]
  preferred_lang: string
  preferred_res: string
  exclude_batch: boolean
  exclude_specials: boolean
}

export interface Subscription {
  id: number
  mikan_id: string
  bgm_id: number
  title: string
  title_cn: string
  cover_url: string
  season: number
  episode_offset: number
  total_episodes: number
  weekday: number
  subgroup_id: string
  subgroup_name: string
  rss_url: string
  status: 'watching' | 'completed' | 'paused'
  season_tag: string
  auto_download: 'inherit' | 'on' | 'off'
  start_episode: number
  watched_episode: number
  filter: FilterRule
  downloaded_count: number
  latest_episode: string
  last_checked_at: string
  created_at: string
}

export interface SeasonOption {
  year: number
  season_str: string
  label: string
  key: string
}

export interface SeasonAnime {
  mikan_id: string
  title: string
  cover_url: string
  weekday: number
}

export interface SubgroupInfo {
  subgroup_id: string
  subgroup_name: string
  rss_url: string
  latest_title: string
  latest_ep: string
  sample_tags: string[]
  release_count: number
}

export interface BangumiDetailResp {
  detail: {
    mikan_id: string
    title: string
    cover_url: string
    bgm_id: number
    subgroups: SubgroupInfo[]
  }
  bangumi?: {
    id: number
    name: string
    name_cn: string
    summary: string
    total_episodes: number
    score: number
    cover_url: string
    date: string
  } | null
}

export interface RSSItem {
  title: string
  link: string
  torrent_url: string
  torrent_hash: string
  size_bytes: number
  pub_date: string
  episode_num: string
  version?: number
  fansub: string
  tags?: string[]
  matched: boolean
  reason: string
}

export interface Episode {
  id: number
  sub_id: number
  sub_title: string
  title: string
  episode_num: string
  fansub: string
  torrent_hash?: string
  torrent_url?: string
  gid: string
  status: string
  progress: number
  speed: number
  completed_bytes?: number
  size_bytes: number
  connections?: number
  seeders?: number
  src_path: string
  dest_path: string
  error_msg: string
  version?: number
  hidden?: boolean
  created_at: string
  updated_at: string
}

export interface ArchiveRecord {
  id: number
  episode_id: number
  sub_id: number
  anime_title: string
  episode_num: string
  original_path: string
  archived_path: string
  mode: string
  reverted: boolean
  created_at: string
}

export interface BackupPayload {
  version: number
  exported_at: string
  settings: Settings
  subscriptions: Subscription[]
}

export interface AppStatus {
  checking: boolean
  last_run: string
  last_err: string
  aria2_running: boolean
  download_speed: number
  upload_speed: number
  num_active: number
  num_waiting: number
  disk_free_gb?: number
  disk_total_gb?: number
  disk_low?: boolean
  watching_count: number
  completed_count: number
  paused_count: number
  current_season: SeasonOption
}

async function req<T>(url: string, init?: RequestInit): Promise<T> {
  const res = await fetch(url, {
    headers: { 'Content-Type': 'application/json' },
    ...init,
  })
  const data = await res.json().catch(() => ({}))
  if (!res.ok) {
    throw new Error(data.error || `请求失败 (${res.status})`)
  }
  return data as T
}

export const api = {
  getStatus: () => req<AppStatus>('/api/status'),
  getSettings: () => req<Settings>('/api/settings'),
  saveSettings: (s: Settings) => req<Settings>('/api/settings', { method: 'PUT', body: JSON.stringify(s) }),
  pickFolder: () => req<{ path: string }>('/api/system/pick-folder', { method: 'POST' }),
  pickFile: (title: string, filter: string) =>
    req<{ path: string }>('/api/system/pick-file', { method: 'POST', body: JSON.stringify({ title, filter }) }),
  openPath: (path: string) => req<{ ok: boolean }>('/api/system/open-path', { method: 'POST', body: JSON.stringify({ path }) }),
  playFile: (path: string, sub_id?: number, episode_num?: string) =>
    req<{ ok: boolean }>('/api/system/play-file', {
      method: 'POST',
      body: JSON.stringify({ path, sub_id: sub_id || 0, episode_num: episode_num || '' }),
    }),
  detectProxy: () => req<{ system_proxy: string }>('/api/system/proxy-detect'),
  syncTitleBarTheme: (dark: boolean) =>
    req<{ ok: boolean }>('/api/system/titlebar-theme', { method: 'POST', body: JSON.stringify({ dark }) }),
  testWebhook: (url: string) =>
    req<{ ok: boolean }>('/api/webhook/test', { method: 'POST', body: JSON.stringify({ url }) }),
  exportBackup: () => req<BackupPayload>('/api/backup/export'),
  importBackup: (payload: BackupPayload) => req<{ ok: boolean; imported: number }>('/api/backup/import', { method: 'POST', body: JSON.stringify(payload) }),
  restartEngine: () => req<{ ok: boolean }>('/api/engine/restart', { method: 'POST' }),
  syncTrackers: () => req<{ count: number; trackers: string }>('/api/trackers/sync', { method: 'POST' }),

  getSeasons: () => req<{ current: SeasonOption; options: SeasonOption[] }>('/api/discover/seasons'),
  getSeasonAnime: (year: number, season: string, refresh = false) =>
    req<{ year: number; season: string; items: SeasonAnime[] }>(
      `/api/discover/season?year=${year}&season=${encodeURIComponent(season)}${refresh ? '&refresh=1' : ''}`
    ),
  searchAnime: (q: string) =>
    req<{ query: string; items: SeasonAnime[] }>(`/api/discover/search?q=${encodeURIComponent(q)}`),
  getBangumiDetail: (mikanId: string) => req<BangumiDetailResp>(`/api/discover/detail/${encodeURIComponent(mikanId)}`),

  listSubs: (status = 'all') => req<Subscription[]>(`/api/subscriptions?status=${status}`),
  createSub: (sub: Partial<Subscription> & { upsert_by_mikan?: boolean }) =>
    req<Subscription>('/api/subscriptions', { method: 'POST', body: JSON.stringify(sub) }),
  updateSub: (id: number, sub: Partial<Subscription>) =>
    req<Subscription>(`/api/subscriptions/${id}`, { method: 'PUT', body: JSON.stringify(sub) }),
  updateSubStatus: (id: number, status: string) =>
    req<{ ok: boolean }>(`/api/subscriptions/${id}/status`, { method: 'POST', body: JSON.stringify({ status }) }),
  updateSubWatched: (id: number, watched_episode: number) =>
    req<{ ok: boolean }>(`/api/subscriptions/${id}/watched`, {
      method: 'POST',
      body: JSON.stringify({ watched_episode }),
    }),
  openSubFolder: (id: number) => req<{ ok: boolean; path: string }>(`/api/subscriptions/${id}/open-folder`, { method: 'POST' }),
  scanLocalSub: (id: number) => req<{ ok: boolean; added: number }>(`/api/subscriptions/${id}/scan-local`, { method: 'POST' }),
  listSubEpisodes: (id: number) => req<Episode[]>(`/api/subscriptions/${id}/episodes`),
  deleteSub: (id: number) => req<{ ok: boolean }>(`/api/subscriptions/${id}`, { method: 'DELETE' }),
  checkSubNow: (id: number) => req<{ ok: boolean; added: number }>(`/api/subscriptions/${id}/check`, { method: 'POST' }),
  checkAllNow: () => req<{ started: boolean }>('/api/check-now', { method: 'POST' }),
  previewRSS: (rss_url: string, filter: FilterRule) =>
    req<RSSItem[]>('/api/rss/preview', { method: 'POST', body: JSON.stringify({ rss_url, filter }) }),

  listDownloads: () => req<Episode[]>('/api/downloads'),
  downloadAction: (episode_id: number, gid: string, action: 'pause' | 'resume' | 'delete' | 'retry' | 'rearchive') =>
    req<{ ok: boolean }>('/api/downloads/action', { method: 'POST', body: JSON.stringify({ episode_id, gid, action }) }),
  downloadBulk: (action: 'pause_all' | 'resume_all' | 'clear_finished') =>
    req<{ ok: boolean }>('/api/downloads/bulk', { method: 'POST', body: JSON.stringify({ action }) }),
  manualDownload: (sub_id: number, item: RSSItem, force = false) =>
    req<{ ok: boolean }>('/api/downloads/manual', { method: 'POST', body: JSON.stringify({ sub_id, item, force }) }),
  batchDownload: (sub_id: number, items: RSSItem[]) =>
    req<{ ok: boolean; added: number; skipped: number; failed: number }>('/api/downloads/batch', {
      method: 'POST',
      body: JSON.stringify({ sub_id, items }),
    }),
  directDownload: (payload: { sub_id: number; title?: string; uri?: string; torrent_path?: string }) =>
    req<{ ok: boolean }>('/api/downloads/direct', { method: 'POST', body: JSON.stringify(payload) }),

  listHistory: () => req<ArchiveRecord[]>('/api/history'),
  revertHistory: (id: number) => req<{ ok: boolean }>('/api/history/revert', { method: 'POST', body: JSON.stringify({ id }) }),
}

export function coverSrc(rawUrl?: string): string {
  if (!rawUrl) return '/logo.png'
  if (rawUrl.startsWith('/')) return rawUrl
  return `/api/cover?url=${encodeURIComponent(rawUrl)}`
}

export function formatBytes(bytes: number): string {
  if (!bytes || bytes <= 0) return '0 B'
  const units = ['B', 'KB', 'MB', 'GB', 'TB']
  let i = 0
  let v = bytes
  while (v >= 1024 && i < units.length - 1) {
    v /= 1024
    i++
  }
  return `${v.toFixed(i >= 2 ? 1 : 0)} ${units[i]}`
}

export function formatSpeed(bytesPerSec: number): string {
  if (!bytesPerSec || bytesPerSec <= 0) return '0 KB/s'
  return `${formatBytes(bytesPerSec)}/s`
}

export const WEEKDAY_NAMES: Record<number, string> = {
  1: '周一',
  2: '周二',
  3: '周三',
  4: '周四',
  5: '周五',
  6: '周六',
  0: '周日',
  7: '剧场版',
  8: 'OVA',
}
