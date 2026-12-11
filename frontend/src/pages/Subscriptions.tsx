import { useEffect, useState } from 'react'
import {
  RefreshCw,
  Trash2,
  CheckCircle2,
  PauseCircle,
  PlayCircle,
  ListVideo,
  Plus,
  X,
  Loader2,
  SlidersHorizontal,
  FolderSearch,
  FolderOpen,
  Search,
  Download,
  Minus,
  Eye,
  FlaskConical,
} from 'lucide-react'
import { api, coverSrc, Episode, FilterRule, formatBytes, RSSItem, Subscription, WEEKDAY_NAMES } from '../api'

interface Props {
  subs: Subscription[]
  onRefresh: () => void
  onToast: (msg: string) => void
}

type StatusFilter = 'all' | 'watching' | 'completed' | 'paused'

const WEEKDAY_OPTIONS = [
  { id: 1, label: '周一' },
  { id: 2, label: '周二' },
  { id: 3, label: '周三' },
  { id: 4, label: '周四' },
  { id: 5, label: '周五' },
  { id: 6, label: '周六' },
  { id: 0, label: '周日' },
  { id: 7, label: '剧场版' },
  { id: 8, label: 'OVA' },
  { id: -1, label: '不定期' },
]

function itemKey(it: RSSItem, idx: number): string {
  return it.torrent_hash || it.torrent_url || `${it.title}-${idx}`
}

export function Subscriptions({ subs, onRefresh, onToast }: Props) {
  const [filterTab, setFilterTab] = useState<StatusFilter>('all')
  const [showCustomModal, setShowCustomModal] = useState(false)
  const [customTitle, setCustomTitle] = useState('')
  const [customRSS, setCustomRSS] = useState('')
  const [customSeason, setCustomSeason] = useState(1)
  const [confirmRemoveId, setConfirmRemoveId] = useState<number | null>(null)

  // Episode workbench state
  const [inspectSub, setInspectSub] = useState<Subscription | null>(null)
  const [rssItems, setRssItems] = useState<RSSItem[]>([])
  const [subEpisodes, setSubEpisodes] = useState<Episode[]>([])
  const [rssLoading, setRssLoading] = useState(false)
  const [rssSearch, setRssSearch] = useState('')
  const [onlyMatched, setOnlyMatched] = useState(false)
  const [selectedKeys, setSelectedKeys] = useState<Set<string>>(new Set())
  const [busyKeys, setBusyKeys] = useState<Set<string>>(new Set())
  const [batchSubmitting, setBatchSubmitting] = useState(false)

  // Subscription editor modal state
  const [editSub, setEditSub] = useState<Subscription | null>(null)
  const [includeText, setIncludeText] = useState('')
  const [excludeText, setExcludeText] = useState('')
  const [savingEdit, setSavingEdit] = useState(false)
  const [testingRule, setTestingRule] = useState(false)
  const [ruleTestSummary, setRuleTestSummary] = useState('')
  const [scanningLocal, setScanningLocal] = useState(false)

  useEffect(() => {
    if (!inspectSub && !showCustomModal && !editSub) return
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        setInspectSub(null)
        setShowCustomModal(false)
        setEditSub(null)
      }
    }
    window.addEventListener('keydown', onKeyDown)
    return () => window.removeEventListener('keydown', onKeyDown)
  }, [inspectSub, showCustomModal, editSub])

  useEffect(() => {
    if (confirmRemoveId === null) return
    const t = window.setTimeout(() => setConfirmRemoveId(null), 3000)
    return () => window.clearTimeout(t)
  }, [confirmRemoveId])

  const list = subs.filter((s) => filterTab === 'all' || s.status === filterTab)

  const changeStatus = async (sub: Subscription, st: 'watching' | 'completed' | 'paused') => {
    try {
      await api.updateSubStatus(sub.id, st)
      onToast('状态已更新')
      onRefresh()
    } catch (e: unknown) {
      onToast(e instanceof Error ? e.message : '更新状态失败')
    }
  }

  const adjustWatched = async (sub: Subscription, delta: number) => {
    const next = Math.max(0, (sub.watched_episode || 0) + delta)
    try {
      await api.updateSubWatched(sub.id, next)
      onRefresh()
    } catch (e: unknown) {
      onToast(e instanceof Error ? e.message : '更新观看进度失败')
    }
  }

  const removeSub = async (sub: Subscription) => {
    if (confirmRemoveId !== sub.id) {
      setConfirmRemoveId(sub.id)
      return
    }
    setConfirmRemoveId(null)
    try {
      await api.deleteSub(sub.id)
      onToast(`已移除《${sub.title_cn || sub.title}》，本地文件已保留`)
      onRefresh()
    } catch (e: unknown) {
      onToast(e instanceof Error ? e.message : '移除订阅失败')
    }
  }

  const checkOne = async (sub: Subscription) => {
    try {
      const res = await api.checkSubNow(sub.id)
      onToast(res.added > 0 ? `已加入 ${res.added} 集到下载队列` : '暂无新集（若未开启自动下载可在剧集列表中手动选集）')
      onRefresh()
    } catch (e: unknown) {
      onToast(e instanceof Error ? e.message : '检查更新失败')
    }
  }

  const openBackfill = async (sub: Subscription) => {
    setInspectSub(sub)
    setRssItems([])
    setSubEpisodes([])
    setRssSearch('')
    setOnlyMatched(false)
    setSelectedKeys(new Set())
    setRssLoading(true)
    try {
      const [items, eps] = await Promise.all([
        api.previewRSS(sub.rss_url, sub.filter),
        api.listSubEpisodes(sub.id).catch(() => [] as Episode[]),
      ])
      setRssItems(items)
      setSubEpisodes(eps)
    } catch (e: unknown) {
      onToast(e instanceof Error ? e.message : '获取剧集列表失败')
    } finally {
      setRssLoading(false)
    }
  }

  const refreshSubEpisodes = async (subId: number) => {
    try {
      const eps = await api.listSubEpisodes(subId)
      setSubEpisodes(eps)
    } catch {
      // ignore
    }
  }

  const findLocalMatch = (it: RSSItem): { ep?: Episode; exact: boolean; isNewerVersion: boolean } => {
    if (it.torrent_hash) {
      const exactHash = subEpisodes.find((e) => e.torrent_hash && e.torrent_hash.toLowerCase() === it.torrent_hash.toLowerCase())
      if (exactHash) return { ep: exactHash, exact: true, isNewerVersion: false }
    }
    if (it.torrent_url) {
      const exactURL = subEpisodes.find((e) => e.torrent_url && e.torrent_url === it.torrent_url)
      if (exactURL) return { ep: exactURL, exact: true, isNewerVersion: false }
    }
    if (it.episode_num) {
      const sameEp = subEpisodes.find(
        (e) => e.episode_num === it.episode_num && e.status !== 'failed' && e.status !== 'archive_failed'
      )
      if (sameEp) {
        const rssVer = it.version || 1
        const localVer = sameEp.version || 1
        return { ep: sameEp, exact: false, isNewerVersion: rssVer > localVer }
      }
    }
    return { exact: false, isNewerVersion: false }
  }

  const manualDownload = async (it: RSSItem, key: string, force = false) => {
    if (!inspectSub || busyKeys.has(key)) return
    setBusyKeys((prev) => new Set(prev).add(key))
    try {
      await api.manualDownload(inspectSub.id, it, force)
      onToast(`已加入下载：第 ${it.episode_num || '?'} 集`)
      onRefresh()
      await refreshSubEpisodes(inspectSub.id)
    } catch (e: unknown) {
      onToast(e instanceof Error ? e.message : '提交下载失败')
    } finally {
      setBusyKeys((prev) => {
        const next = new Set(prev)
        next.delete(key)
        return next
      })
    }
  }

  const submitBatchDownload = async () => {
    if (!inspectSub || selectedKeys.size === 0) return
    const chosen = rssItems.filter((it, idx) => selectedKeys.has(itemKey(it, idx)))
    if (chosen.length === 0) return
    setBatchSubmitting(true)
    try {
      const res = await api.batchDownload(inspectSub.id, chosen)
      onToast(`批量提交完成：新增 ${res.added} 集${res.skipped ? `，跳过已存在 ${res.skipped} 集` : ''}`)
      setSelectedKeys(new Set())
      onRefresh()
      await refreshSubEpisodes(inspectSub.id)
    } catch (e: unknown) {
      onToast(e instanceof Error ? e.message : '批量下载失败')
    } finally {
      setBatchSubmitting(false)
    }
  }

  const playArchived = async (ep: Episode) => {
    try {
      await api.playFile(ep.dest_path, ep.sub_id, ep.episode_num)
      onRefresh()
    } catch (e: unknown) {
      onToast(e instanceof Error ? e.message : '启动播放器失败')
    }
  }

  const openEditor = (sub: Subscription) => {
    const cloned: Subscription = {
      ...sub,
      auto_download: sub.auto_download || 'inherit',
      start_episode: sub.start_episode || 0,
      filter: {
        use_global: sub.filter?.use_global ?? true,
        include_keywords: [...(sub.filter?.include_keywords || [])],
        exclude_keywords: [...(sub.filter?.exclude_keywords || [])],
        preferred_lang: sub.filter?.preferred_lang || '',
        preferred_res: sub.filter?.preferred_res || '',
        exclude_batch: sub.filter?.exclude_batch ?? true,
        exclude_specials: sub.filter?.exclude_specials ?? true,
      },
    }
    setEditSub(cloned)
    setIncludeText(cloned.filter.include_keywords.join(', '))
    setExcludeText(cloned.filter.exclude_keywords.join(', '))
    setRuleTestSummary('')
  }

  const parseKeywords = (raw: string): string[] =>
    raw
      .split(/[,，\n]/)
      .map((s) => s.trim())
      .filter(Boolean)

  const buildEditedFilter = (base: FilterRule): FilterRule => ({
    ...base,
    include_keywords: parseKeywords(includeText),
    exclude_keywords: parseKeywords(excludeText),
  })

  const saveEditor = async () => {
    if (!editSub) return
    setSavingEdit(true)
    try {
      const payload: Subscription = {
        ...editSub,
        filter: buildEditedFilter(editSub.filter),
      }
      await api.updateSub(editSub.id, payload)
      onToast(`已更新《${payload.title_cn || payload.title}》配置`)
      setEditSub(null)
      onRefresh()
    } catch (e: unknown) {
      onToast(e instanceof Error ? e.message : '保存订阅失败')
    } finally {
      setSavingEdit(false)
    }
  }

  const testEditorRule = async () => {
    if (!editSub) return
    setTestingRule(true)
    setRuleTestSummary('')
    try {
      const items = await api.previewRSS(editSub.rss_url, buildEditedFilter(editSub.filter))
      const matched = items.filter((i) => i.matched).length
      setRuleTestSummary(`规则测试完成：共 ${items.length} 条，命中 ${matched} 条`)
    } catch (e: unknown) {
      setRuleTestSummary(e instanceof Error ? e.message : '预览失败')
    } finally {
      setTestingRule(false)
    }
  }

  const scanLocalForSub = async (subId: number) => {
    setScanningLocal(true)
    try {
      const res = await api.scanLocalSub(subId)
      onToast(res.added > 0 ? `已扫描并关联本地 ${res.added} 集视频` : '本地目录暂无未关联的新剧集')
      onRefresh()
    } catch (e: unknown) {
      onToast(e instanceof Error ? e.message : '扫描本地目录失败')
    } finally {
      setScanningLocal(false)
    }
  }

  const addCustomSub = async () => {
    if (!customTitle.trim() || !customRSS.trim()) {
      onToast('请填写番名和 RSS 链接')
      return
    }
    try {
      await api.createSub({
        title: customTitle.trim(),
        title_cn: customTitle.trim(),
        rss_url: customRSS.trim(),
        season: customSeason,
        status: 'watching',
        auto_download: 'inherit',
        subgroup_name: '自定义 RSS',
        filter: {
          use_global: true,
          include_keywords: [],
          exclude_keywords: [],
          preferred_lang: '',
          preferred_res: '',
          exclude_batch: true,
          exclude_specials: true,
        },
      })
      setShowCustomModal(false)
      setCustomTitle('')
      setCustomRSS('')
      onToast('已添加订阅')
      onRefresh()
    } catch (e: unknown) {
      onToast(e instanceof Error ? e.message : '添加失败')
    }
  }

  const visibleRssItems = rssItems
    .map((it, idx) => ({ it, idx, key: itemKey(it, idx), match: findLocalMatch(it) }))
    .filter(({ it }) => {
      if (onlyMatched && !it.matched) return false
      if (rssSearch.trim()) {
        const kw = rssSearch.trim().toLowerCase()
        if (!it.title.toLowerCase().includes(kw) && !(it.episode_num || '').toLowerCase().includes(kw)) {
          return false
        }
      }
      return true
    })

  const selectAllUndownloaded = () => {
    const next = new Set<string>()
    for (const row of visibleRssItems) {
      if (!row.match.ep || row.match.isNewerVersion) {
        if (!onlyMatched || row.it.matched) {
          next.add(row.key)
        }
      }
    }
    setSelectedKeys(next)
  }

  const toggleSelectKey = (key: string) => {
    setSelectedKeys((prev) => {
      const next = new Set(prev)
      if (next.has(key)) next.delete(key)
      else next.add(key)
      return next
    })
  }

  return (
    <div className="space-y-5 pb-8">
      <div className="flex flex-wrap items-center justify-between gap-3 pb-4 border-b border-white/[0.07]">
        <div>
          <h1 className="text-xl font-semibold text-white">订阅</h1>
          <p className="text-xs text-zinc-400 mt-0.5">支持单番独立筛选与自动开关、集数偏移、本地扫库与批量补番</p>
        </div>
        <button
          onClick={() => setShowCustomModal(true)}
          className="flex items-center gap-1.5 px-3.5 py-2 rounded-lg bg-[#1A1C22] hover:bg-[#22252D] border border-white/[0.08] text-xs font-medium text-zinc-200 transition cursor-pointer"
        >
          <Plus className="w-3.5 h-3.5" />
          添加 RSS 源
        </button>
      </div>

      <div className="flex items-center gap-1.5 flex-wrap">
        {(
          [
            { id: 'all', label: `全部 (${subs.length})` },
            { id: 'watching', label: `追番中 (${subs.filter((s) => s.status === 'watching').length})` },
            { id: 'completed', label: `已完结 (${subs.filter((s) => s.status === 'completed').length})` },
            { id: 'paused', label: `已暂停 (${subs.filter((s) => s.status === 'paused').length})` },
          ] as { id: StatusFilter; label: string }[]
        ).map((t) => (
          <button
            key={t.id}
            onClick={() => setFilterTab(t.id)}
            className={`px-3 py-1.5 rounded-lg text-xs font-medium transition cursor-pointer ${
              filterTab === t.id
                ? 'btn-primary font-semibold'
                : 'bg-[#16181D] text-zinc-400 hover:text-zinc-100 hover:bg-white/[0.07] border border-white/[0.06]'
            }`}
          >
            {t.label}
          </button>
        ))}
      </div>

      {list.length === 0 ? (
        <div className="surface-card rounded-2xl p-12 text-center text-zinc-400 text-xs">暂无订阅</div>
      ) : (
        <div className="space-y-2.5">
          {list.map((sub) => (
            <div key={sub.id} className="surface-card rounded-xl p-3.5 flex items-center gap-4">
              <img
                src={coverSrc(sub.cover_url)}
                alt={sub.title_cn || sub.title}
                className="w-12 h-16 rounded-lg object-cover bg-zinc-900 shrink-0"
              />
              <div className="min-w-0 flex-1">
                <div className="flex items-center gap-2 flex-wrap">
                  <span className="font-medium text-white text-sm truncate">{sub.title_cn || sub.title}</span>
                  <span className="px-1.5 py-0.5 rounded bg-white/[0.07] text-[11px] text-zinc-300">
                    S{String(sub.season).padStart(2, '0')}
                  </span>
                  {sub.episode_offset !== 0 && (
                    <span className="px-1.5 py-0.5 rounded bg-white/[0.06] text-[11px] text-zinc-400">
                      偏移 {sub.episode_offset > 0 ? `+${sub.episode_offset}` : sub.episode_offset}
                    </span>
                  )}
                  {sub.season_tag && (
                    <span className="px-1.5 py-0.5 rounded bg-white/[0.05] text-[11px] text-zinc-400">
                      {sub.season_tag}
                    </span>
                  )}
                  <span
                    className={`px-1.5 py-0.5 rounded text-[11px] font-medium ${
                      sub.status === 'watching'
                        ? 'bg-emerald-500/15 text-emerald-300'
                        : sub.status === 'completed'
                        ? 'bg-sky-500/15 text-sky-300'
                        : 'bg-amber-500/15 text-amber-300'
                    }`}
                  >
                    {sub.status === 'watching' ? '追番中' : sub.status === 'completed' ? '已完结' : '已暂停'}
                  </span>
                  {sub.auto_download === 'on' && (
                    <span className="px-1.5 py-0.5 rounded bg-emerald-500/12 text-emerald-300 text-[11px]">自动追更</span>
                  )}
                  {sub.auto_download === 'off' && (
                    <span className="px-1.5 py-0.5 rounded bg-white/[0.06] text-zinc-400 text-[11px]">仅手动</span>
                  )}
                </div>

                <div className="text-xs text-zinc-400 mt-1.5 flex items-center gap-3 flex-wrap">
                  <span>{sub.subgroup_name || '默认源'}</span>
                  <span>·</span>
                  <span>{WEEKDAY_NAMES[sub.weekday] || '不定期'}</span>
                  <span>·</span>
                  <span className="tabular-nums">
                    已下载 {sub.downloaded_count}
                    {sub.total_episodes > 0 ? ` / ${sub.total_episodes} 集` : ' 集'}
                  </span>
                  <span>·</span>
                  <span className="inline-flex items-center gap-1.5">
                    <Eye className="w-3 h-3 text-sky-300" />
                    <button
                      onClick={() => adjustWatched(sub, -1)}
                      className="w-4 h-4 rounded bg-white/[0.07] hover:bg-white/[0.14] inline-flex items-center justify-center text-zinc-300 cursor-pointer"
                      title="已看集数 -1"
                    >
                      <Minus className="w-2.5 h-2.5" />
                    </button>
                    <span className="tabular-nums text-zinc-200">已看 {sub.watched_episode || 0}</span>
                    <button
                      onClick={() => adjustWatched(sub, 1)}
                      className="w-4 h-4 rounded bg-white/[0.07] hover:bg-white/[0.14] inline-flex items-center justify-center text-zinc-300 cursor-pointer"
                      title="已看集数 +1"
                    >
                      <Plus className="w-2.5 h-2.5" />
                    </button>
                  </span>
                </div>
              </div>

              <div className="flex items-center gap-1.5 shrink-0">
                <button
                  onClick={() => openBackfill(sub)}
                  className="flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-white/[0.07] hover:bg-white/[0.12] text-xs text-zinc-200 transition cursor-pointer"
                  title="打开剧集补番工作台"
                >
                  <ListVideo className="w-3.5 h-3.5" />
                  剧集列表
                </button>
                <button
                  onClick={() => openEditor(sub)}
                  className="p-2 rounded-lg bg-white/[0.05] hover:bg-white/[0.12] text-zinc-300 hover:text-white transition cursor-pointer"
                  title="编辑订阅与筛选规则"
                >
                  <SlidersHorizontal className="w-3.5 h-3.5" />
                </button>
                {sub.status === 'watching' && (
                  <button
                    onClick={() => checkOne(sub)}
                    className="p-2 rounded-lg bg-white/[0.05] hover:bg-white/[0.12] text-zinc-300 hover:text-white transition cursor-pointer"
                    title="检查更新"
                  >
                    <RefreshCw className="w-3.5 h-3.5" />
                  </button>
                )}
                {sub.status !== 'watching' ? (
                  <button
                    onClick={() => changeStatus(sub, 'watching')}
                    className="p-2 rounded-lg bg-emerald-500/15 hover:bg-emerald-500/25 text-emerald-300 transition cursor-pointer"
                    title="恢复订阅"
                  >
                    <PlayCircle className="w-3.5 h-3.5" />
                  </button>
                ) : (
                  <>
                    <button
                      onClick={() => changeStatus(sub, 'paused')}
                      className="p-2 rounded-lg bg-white/[0.05] hover:bg-amber-500/20 text-zinc-400 hover:text-amber-300 transition cursor-pointer"
                      title="暂停"
                    >
                      <PauseCircle className="w-3.5 h-3.5" />
                    </button>
                    <button
                      onClick={() => changeStatus(sub, 'completed')}
                      className="p-2 rounded-lg bg-white/[0.05] hover:bg-sky-500/20 text-zinc-400 hover:text-sky-300 transition cursor-pointer"
                      title="标记为完结"
                    >
                      <CheckCircle2 className="w-3.5 h-3.5" />
                    </button>
                  </>
                )}
                <button
                  onClick={() => removeSub(sub)}
                  className={`rounded-lg transition cursor-pointer ${
                    confirmRemoveId === sub.id
                      ? 'px-2.5 py-1.5 bg-rose-500/20 text-rose-300 text-xs font-medium'
                      : 'p-2 bg-white/[0.05] hover:bg-rose-500/20 text-zinc-400 hover:text-rose-300'
                  }`}
                  title="移除订阅（保留本地文件）"
                >
                  {confirmRemoveId === sub.id ? '确认移除' : <Trash2 className="w-3.5 h-3.5" />}
                </button>
              </div>
            </div>
          ))}
        </div>
      )}

      {/* Episode Workbench Modal */}
      {inspectSub && (
        <div
          onClick={() => setInspectSub(null)}
          className="fixed inset-0 z-50 flex items-center justify-center bg-black/70 backdrop-blur-sm p-5"
        >
          <div
            onClick={(e) => e.stopPropagation()}
            className="w-full max-w-4xl max-h-[86vh] flex flex-col rounded-2xl bg-[#14161A] border border-white/[0.09] shadow-2xl overflow-hidden"
          >
            <div className="px-5 py-4 border-b border-white/[0.07] flex items-center justify-between gap-3">
              <div className="min-w-0">
                <h3 className="text-sm font-semibold text-white truncate">
                  追番工作台 · {inspectSub.title_cn || inspectSub.title}
                </h3>
                <p className="text-xs text-zinc-400 mt-0.5">
                  可勾选多集一键批量补番；已归档集数可直接播放并同步观看进度
                </p>
              </div>
              <button
                onClick={() => setInspectSub(null)}
                className="p-1.5 rounded-lg bg-white/[0.05] hover:bg-white/[0.1] text-zinc-400 hover:text-white cursor-pointer shrink-0"
              >
                <X className="w-4 h-4" />
              </button>
            </div>

            {/* Workbench toolbar */}
            {!rssLoading && rssItems.length > 0 && (
              <div className="px-5 py-2.5 border-b border-white/[0.06] bg-white/[0.02] flex items-center justify-between gap-2.5 flex-wrap">
                <div className="flex items-center gap-2.5 flex-wrap">
                  <div className="relative">
                    <Search className="w-3.5 h-3.5 text-zinc-400 absolute left-2.5 top-1/2 -translate-y-1/2" />
                    <input
                      value={rssSearch}
                      onChange={(e) => setRssSearch(e.target.value)}
                      placeholder="过滤集数 / 标签（如 简日 / MKV）"
                      className="field-input rounded-lg pl-8 pr-3 py-1 text-xs w-56"
                    />
                  </div>
                  <label className="inline-flex items-center gap-1.5 text-xs text-zinc-300 cursor-pointer">
                    <input
                      type="checkbox"
                      checked={onlyMatched}
                      onChange={(e) => setOnlyMatched(e.target.checked)}
                      className="accent-zinc-300 w-3.5 h-3.5"
                    />
                    仅看符合偏好
                  </label>
                </div>
                <div className="flex items-center gap-2">
                  <button
                    onClick={selectAllUndownloaded}
                    className="px-2.5 py-1 rounded-lg bg-white/[0.07] hover:bg-white/[0.12] text-xs text-zinc-200 cursor-pointer"
                  >
                    全选未下载
                  </button>
                  {selectedKeys.size > 0 && (
                    <button
                      onClick={() => setSelectedKeys(new Set())}
                      className="px-2.5 py-1 rounded-lg bg-white/[0.05] hover:bg-white/[0.1] text-xs text-zinc-400 cursor-pointer"
                    >
                      清空勾选
                    </button>
                  )}
                  <button
                    disabled={selectedKeys.size === 0 || batchSubmitting}
                    onClick={submitBatchDownload}
                    className="flex items-center gap-1 px-3 py-1 rounded-lg btn-primary text-xs font-semibold cursor-pointer disabled:opacity-45"
                  >
                    <Download className="w-3.5 h-3.5" />
                    {batchSubmitting ? '提交中...' : `批量下载 (${selectedKeys.size})`}
                  </button>
                </div>
              </div>
            )}

            <div className="p-4 overflow-y-auto flex-1 space-y-2">
              {rssLoading ? (
                <div className="py-12 flex flex-col items-center gap-2 text-zinc-400 text-xs">
                  <Loader2 className="w-5 h-5 animate-spin text-zinc-300" />
                  正在拉取 RSS 剧集与本地状态...
                </div>
              ) : visibleRssItems.length === 0 ? (
                <div className="py-10 text-center text-zinc-500 text-xs">暂无符合条件的条目</div>
              ) : (
                visibleRssItems.map(({ it, key, match }) => {
                  const localEp = match.ep
                  const isArchived = localEp?.status === 'archived' && Boolean(localEp.dest_path)
                  const isDownloading = localEp?.status === 'downloading' || localEp?.status === 'pending'
                  const isBusy = busyKeys.has(key)
                  const checked = selectedKeys.has(key)

                  return (
                    <div
                      key={key}
                      className={`p-3 rounded-xl border flex items-center justify-between gap-3 transition ${
                        checked
                          ? 'bg-white/[0.07] border-white/30'
                          : 'bg-[#1A1C22] border-white/[0.07]'
                      }`}
                    >
                      <input
                        type="checkbox"
                        checked={checked}
                        onChange={() => toggleSelectKey(key)}
                        className="accent-zinc-300 w-4 h-4 shrink-0 cursor-pointer"
                      />
                      <div className="min-w-0 flex-1 space-y-1.5">
                        <div className="text-xs font-medium text-zinc-100 leading-snug break-all" title={it.title}>
                          {it.title}
                        </div>
                        <div className="flex items-center gap-1.5 flex-wrap text-[11px]">
                          {it.episode_num && (
                            <span className="px-1.5 py-0.5 rounded bg-white/[0.1] text-white font-medium">
                              第 {it.episode_num} 集
                            </span>
                          )}
                          {it.version && it.version >= 2 && (
                            <span className="px-1.5 py-0.5 rounded bg-amber-500/20 text-amber-300 font-medium">
                              修订版 v{it.version}
                            </span>
                          )}
                          {localEp && !match.isNewerVersion && (
                            <span
                              className={`px-1.5 py-0.5 rounded font-medium ${
                                localEp.status === 'archived'
                                  ? 'bg-emerald-500/15 text-emerald-300'
                                  : localEp.status === 'downloading'
                                  ? 'bg-sky-500/15 text-sky-300'
                                  : localEp.status === 'failed' || localEp.status === 'archive_failed'
                                  ? 'bg-rose-500/15 text-rose-300'
                                  : 'bg-white/[0.08] text-zinc-300'
                              }`}
                            >
                              {localEp.status === 'archived'
                                ? '已归档'
                                : localEp.status === 'downloading'
                                ? `下载中 ${(localEp.progress || 0).toFixed(0)}%`
                                : localEp.status === 'pending'
                                ? '排队中'
                                : localEp.status === 'paused'
                                ? '已暂停'
                                : '失败'}
                            </span>
                          )}
                          {match.isNewerVersion && (
                            <span className="px-1.5 py-0.5 rounded bg-amber-500/15 text-amber-300">可替换旧版</span>
                          )}
                          {it.fansub && (
                            <span className="px-1.5 py-0.5 rounded bg-white/[0.06] text-zinc-300">{it.fansub}</span>
                          )}
                          {(it.tags || []).map((tag) => {
                            const isLang =
                              tag.includes('简') || tag.includes('繁') || tag.includes('字幕') || tag.includes('双语')
                            return (
                              <span
                                key={tag}
                                className={`px-1.5 py-0.5 rounded border ${
                                  isLang
                                    ? 'bg-sky-500/12 border-sky-400/25 text-sky-300'
                                    : 'bg-white/[0.04] border-white/[0.08] text-zinc-300'
                                }`}
                              >
                                {tag}
                              </span>
                            )
                          })}
                          {it.size_bytes > 0 && (
                            <span className="px-1.5 py-0.5 rounded bg-white/[0.04] text-zinc-400 tabular-nums">
                              {formatBytes(it.size_bytes)}
                            </span>
                          )}
                          <span className={`ml-1 ${it.matched ? 'text-emerald-400' : 'text-zinc-500'}`}>{it.reason}</span>
                        </div>
                      </div>

                      <div className="flex items-center gap-1.5 shrink-0">
                        {isArchived && localEp && !match.isNewerVersion ? (
                          <>
                            <button
                              onClick={() => playArchived(localEp)}
                              className="flex items-center gap-1 px-3 py-1.5 rounded-lg btn-primary text-xs font-semibold cursor-pointer"
                            >
                              <PlayCircle className="w-3.5 h-3.5" />
                              播放
                            </button>
                            <button
                              onClick={() => api.openPath(localEp.dest_path).catch(() => {})}
                              className="p-2 rounded-lg bg-white/[0.07] hover:bg-white/[0.14] text-zinc-200 cursor-pointer"
                              title="打开所在目录"
                            >
                              <FolderOpen className="w-3.5 h-3.5" />
                            </button>
                          </>
                        ) : isDownloading ? (
                          <span className="px-3 py-1.5 rounded-lg bg-sky-500/15 text-sky-300 text-xs font-medium">
                            下载中
                          </span>
                        ) : (
                          <button
                            disabled={isBusy}
                            onClick={() => manualDownload(it, key, match.isNewerVersion)}
                            className="px-3.5 py-1.5 rounded-lg btn-primary text-xs font-semibold transition cursor-pointer disabled:opacity-50"
                          >
                            {isBusy ? '提交中...' : match.isNewerVersion ? '替换下载' : '下载'}
                          </button>
                        )}
                      </div>
                    </div>
                  )
                })
              )}
            </div>
          </div>
        </div>
      )}

      {/* Subscription Editor Modal */}
      {editSub && (
        <div
          onClick={() => setEditSub(null)}
          className="fixed inset-0 z-50 flex items-center justify-center bg-black/70 backdrop-blur-sm p-5"
        >
          <div
            onClick={(e) => e.stopPropagation()}
            className="w-full max-w-2xl max-h-[86vh] flex flex-col rounded-2xl bg-[#14161A] border border-white/[0.1] shadow-2xl overflow-hidden"
          >
            <div className="px-5 py-4 border-b border-white/[0.08] flex items-center justify-between">
              <div>
                <h3 className="text-sm font-semibold text-white">编辑订阅与专属筛选规则</h3>
                <p className="text-xs text-zinc-400 mt-0.5">{editSub.title}</p>
              </div>
              <button
                onClick={() => setEditSub(null)}
                className="p-1.5 rounded-lg bg-white/[0.05] hover:bg-white/[0.1] text-zinc-400 hover:text-white cursor-pointer"
              >
                <X className="w-4 h-4" />
              </button>
            </div>

            <div className="p-5 overflow-y-auto flex-1 space-y-5">
              {/* Basic archive info */}
              <div className="space-y-3">
                <div className="text-xs font-semibold text-zinc-300">归档与进度信息</div>
                <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                  <div className="sm:col-span-2">
                    <label className="text-[11px] text-zinc-400">中文归档番名（用于目录与重命名）</label>
                    <input
                      value={editSub.title_cn}
                      onChange={(e) => setEditSub({ ...editSub, title_cn: e.target.value })}
                      className="mt-1 w-full field-input rounded-lg px-3 py-2 text-xs"
                    />
                  </div>
                  <div>
                    <label className="text-[11px] text-zinc-400">归档季数 (Season)</label>
                    <input
                      type="number"
                      min={1}
                      max={20}
                      value={editSub.season}
                      onChange={(e) => setEditSub({ ...editSub, season: Math.max(1, Number(e.target.value) || 1) })}
                      className="mt-1 w-full field-input rounded-lg px-3 py-2 text-xs font-mono"
                    />
                  </div>
                  <div>
                    <label className="text-[11px] text-zinc-400">集数偏移（如第 13 集存为 01 则填 -12）</label>
                    <input
                      type="number"
                      min={-500}
                      max={500}
                      value={editSub.episode_offset}
                      onChange={(e) => setEditSub({ ...editSub, episode_offset: Number(e.target.value) || 0 })}
                      className="mt-1 w-full field-input rounded-lg px-3 py-2 text-xs font-mono"
                    />
                  </div>
                  <div>
                    <label className="text-[11px] text-zinc-400">总集数（0 不自动完结）</label>
                    <input
                      type="number"
                      min={0}
                      max={999}
                      value={editSub.total_episodes}
                      onChange={(e) => setEditSub({ ...editSub, total_episodes: Math.max(0, Number(e.target.value) || 0) })}
                      className="mt-1 w-full field-input rounded-lg px-3 py-2 text-xs font-mono"
                    />
                  </div>
                  <div>
                    <label className="text-[11px] text-zinc-400">放送日（用于 7 天追番周历）</label>
                    <select
                      value={editSub.weekday}
                      onChange={(e) => setEditSub({ ...editSub, weekday: Number(e.target.value) })}
                      className="mt-1 w-full field-select rounded-lg px-3 py-2 text-xs"
                    >
                      {WEEKDAY_OPTIONS.map((w) => (
                        <option key={w.id} value={w.id}>
                          {w.label}
                        </option>
                      ))}
                    </select>
                  </div>
                  <div className="sm:col-span-2">
                    <label className="text-[11px] text-zinc-400">RSS 订阅源地址</label>
                    <input
                      value={editSub.rss_url}
                      onChange={(e) => setEditSub({ ...editSub, rss_url: e.target.value })}
                      className="mt-1 w-full field-input rounded-lg px-3 py-2 text-xs font-mono"
                    />
                  </div>
                </div>
              </div>

              {/* Per-subscription automation */}
              <div className="space-y-3 pt-3 border-t border-white/[0.07]">
                <div className="text-xs font-semibold text-zinc-300">单番自动追更策略</div>
                <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                  <div>
                    <label className="text-[11px] text-zinc-400">自动下载开关</label>
                    <select
                      value={editSub.auto_download || 'inherit'}
                      onChange={(e) =>
                        setEditSub({ ...editSub, auto_download: e.target.value as Subscription['auto_download'] })
                      }
                      className="mt-1 w-full field-select rounded-lg px-3 py-2 text-xs"
                    >
                      <option value="inherit">跟随全局设置</option>
                      <option value="on">强制开启自动追更</option>
                      <option value="off">强制仅手动下载</option>
                    </select>
                  </div>
                  <div>
                    <label className="text-[11px] text-zinc-400">自动追更起始集数（0 不限，如填 6 跳过前 5 集）</label>
                    <input
                      type="number"
                      min={0}
                      max={999}
                      value={editSub.start_episode || 0}
                      onChange={(e) => setEditSub({ ...editSub, start_episode: Math.max(0, Number(e.target.value) || 0) })}
                      className="mt-1 w-full field-input rounded-lg px-3 py-2 text-xs font-mono"
                    />
                  </div>
                </div>
              </div>

              {/* Filter rules */}
              <div className="space-y-3 pt-3 border-t border-white/[0.07]">
                <div className="flex items-center justify-between">
                  <div className="text-xs font-semibold text-zinc-300">独立筛选规则</div>
                  <label className="inline-flex items-center gap-1.5 text-xs text-zinc-300 cursor-pointer">
                    <input
                      type="checkbox"
                      checked={editSub.filter.use_global}
                      onChange={(e) =>
                        setEditSub({ ...editSub, filter: { ...editSub.filter, use_global: e.target.checked } })
                      }
                      className="accent-zinc-300 w-3.5 h-3.5"
                    />
                    沿用全局语言/画质偏好
                  </label>
                </div>

                {!editSub.filter.use_global && (
                  <div className="grid grid-cols-2 gap-3 p-3 rounded-xl bg-white/[0.03] border border-white/[0.06]">
                    <div>
                      <label className="text-[11px] text-zinc-400">独立字幕语言</label>
                      <select
                        value={editSub.filter.preferred_lang || 'chs_jp'}
                        onChange={(e) =>
                          setEditSub({ ...editSub, filter: { ...editSub.filter, preferred_lang: e.target.value } })
                        }
                        className="mt-1 w-full field-select rounded-lg px-2.5 py-1.5 text-xs"
                      >
                        <option value="chs_jp">简日双语</option>
                        <option value="chs">简体中文</option>
                        <option value="cht_jp">繁日双语</option>
                        <option value="any">不限</option>
                      </select>
                    </div>
                    <div>
                      <label className="text-[11px] text-zinc-400">独立分辨率</label>
                      <select
                        value={editSub.filter.preferred_res || '1080p'}
                        onChange={(e) =>
                          setEditSub({ ...editSub, filter: { ...editSub.filter, preferred_res: e.target.value } })
                        }
                        className="mt-1 w-full field-select rounded-lg px-2.5 py-1.5 text-xs"
                      >
                        <option value="1080p">1080P</option>
                        <option value="4k">4K</option>
                        <option value="720p">跳过 4K</option>
                        <option value="any">不限</option>
                      </select>
                    </div>
                    <label className="inline-flex items-center gap-2 text-xs text-zinc-300 cursor-pointer">
                      <input
                        type="checkbox"
                        checked={editSub.filter.exclude_batch}
                        onChange={(e) =>
                          setEditSub({ ...editSub, filter: { ...editSub.filter, exclude_batch: e.target.checked } })
                        }
                        className="accent-zinc-300 w-3.5 h-3.5"
                      />
                      跳过合集包
                    </label>
                    <label className="inline-flex items-center gap-2 text-xs text-zinc-300 cursor-pointer">
                      <input
                        type="checkbox"
                        checked={editSub.filter.exclude_specials}
                        onChange={(e) =>
                          setEditSub({ ...editSub, filter: { ...editSub.filter, exclude_specials: e.target.checked } })
                        }
                        className="accent-zinc-300 w-3.5 h-3.5"
                      />
                      跳过预告/特典
                    </label>
                  </div>
                )}

                <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                  <div>
                    <label className="text-[11px] text-zinc-400">包含关键词（逗号分隔，命中任意即通过）</label>
                    <input
                      value={includeText}
                      onChange={(e) => setIncludeText(e.target.value)}
                      placeholder="例如 简日内封, HEVC"
                      className="mt-1 w-full field-input rounded-lg px-3 py-2 text-xs"
                    />
                  </div>
                  <div>
                    <label className="text-[11px] text-zinc-400">排除关键词（逗号分隔，命中即跳过）</label>
                    <input
                      value={excludeText}
                      onChange={(e) => setExcludeText(e.target.value)}
                      placeholder="例如 MP4, 繁日内嵌"
                      className="mt-1 w-full field-input rounded-lg px-3 py-2 text-xs"
                    />
                  </div>
                </div>

                {/* Rule test & Local scan utilities */}
                <div className="flex items-center gap-2 flex-wrap pt-1">
                  <button
                    disabled={testingRule}
                    onClick={testEditorRule}
                    className="flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-white/[0.07] hover:bg-white/[0.13] text-xs text-zinc-200 cursor-pointer disabled:opacity-50"
                  >
                    <FlaskConical className="w-3.5 h-3.5" />
                    {testingRule ? '测试中...' : '测试规则命中'}
                  </button>
                  <button
                    disabled={scanningLocal}
                    onClick={() => scanLocalForSub(editSub.id)}
                    className="flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-white/[0.07] hover:bg-white/[0.13] text-xs text-zinc-200 cursor-pointer disabled:opacity-50"
                  >
                    <FolderSearch className="w-3.5 h-3.5" />
                    {scanningLocal ? '扫描中...' : '扫描本地已有剧集入库'}
                  </button>
                  {ruleTestSummary && <span className="text-xs text-emerald-300">{ruleTestSummary}</span>}
                </div>
              </div>
            </div>

            <div className="px-5 py-3.5 border-t border-white/[0.08] flex justify-end gap-2">
              <button
                onClick={() => setEditSub(null)}
                className="px-3.5 py-1.5 rounded-lg text-xs text-zinc-400 hover:text-white cursor-pointer"
              >
                取消
              </button>
              <button
                disabled={savingEdit}
                onClick={saveEditor}
                className="px-4 py-1.5 rounded-lg btn-primary text-xs font-semibold cursor-pointer disabled:opacity-50"
              >
                {savingEdit ? '保存中...' : '保存修改'}
              </button>
            </div>
          </div>
        </div>
      )}

      {/* Custom RSS Modal */}
      {showCustomModal && (
        <div
          onClick={() => setShowCustomModal(false)}
          className="fixed inset-0 z-50 flex items-center justify-center bg-black/70 backdrop-blur-sm p-5"
        >
          <div
            onClick={(e) => e.stopPropagation()}
            className="w-full max-w-md rounded-2xl bg-[#14161A] border border-white/[0.1] p-5 space-y-4 shadow-2xl"
          >
            <div className="flex items-center justify-between">
              <h3 className="text-sm font-semibold text-white">添加 RSS 订阅</h3>
              <button
                onClick={() => setShowCustomModal(false)}
                className="p-1.5 rounded-lg bg-white/[0.05] hover:bg-white/[0.1] text-zinc-400 hover:text-white cursor-pointer"
              >
                <X className="w-4 h-4" />
              </button>
            </div>
            <div className="space-y-3">
              <div>
                <label className="text-xs text-zinc-400">番剧名称</label>
                <input
                  value={customTitle}
                  onChange={(e) => setCustomTitle(e.target.value)}
                  placeholder="输入番剧名称"
                  className="mt-1 w-full field-input rounded-lg px-3 py-2 text-sm"
                />
              </div>
              <div>
                <label className="text-xs text-zinc-400">RSS 地址（Mikan / DMHY / Nyaa）</label>
                <input
                  value={customRSS}
                  onChange={(e) => setCustomRSS(e.target.value)}
                  placeholder="https://mikanani.me/RSS/Bangumi?bangumiId=..."
                  className="mt-1 w-full field-input rounded-lg px-3 py-2 text-xs font-mono"
                />
              </div>
              <div>
                <label className="text-xs text-zinc-400">归档季数</label>
                <input
                  type="number"
                  min={1}
                  max={20}
                  value={customSeason}
                  onChange={(e) => setCustomSeason(Math.max(1, Number(e.target.value) || 1))}
                  className="mt-1 w-24 field-input rounded-lg px-3 py-2 text-sm"
                />
              </div>
            </div>
            <div className="flex justify-end gap-2 pt-1">
              <button
                onClick={() => setShowCustomModal(false)}
                className="px-3.5 py-1.5 rounded-lg text-xs text-zinc-400 hover:text-white cursor-pointer"
              >
                取消
              </button>
              <button
                onClick={addCustomSub}
                className="px-4 py-1.5 rounded-lg btn-primary text-xs font-semibold cursor-pointer"
              >
                添加
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  )
}
