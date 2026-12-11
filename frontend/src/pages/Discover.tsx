import { useEffect, useState } from 'react'
import { Search, RefreshCw, Plus, Check, Star, X, Loader2, Tv, Globe, ArrowLeftRight } from 'lucide-react'
import {
  api,
  BangumiDetailResp,
  coverSrc,
  SeasonAnime,
  SeasonOption,
  SubgroupInfo,
  Subscription,
  WEEKDAY_NAMES,
} from '../api'

interface Props {
  subs: Subscription[]
  onSubscribed: () => void
  onToast: (msg: string) => void
}

const DAY_TABS = [
  { id: -1, label: '全部' },
  { id: 1, label: '周一' },
  { id: 2, label: '周二' },
  { id: 3, label: '周三' },
  { id: 4, label: '周四' },
  { id: 5, label: '周五' },
  { id: 6, label: '周六' },
  { id: 0, label: '周日' },
  { id: 7, label: '剧场版 / OVA' },
]

export function Discover({ subs, onSubscribed, onToast }: Props) {
  const [seasons, setSeasons] = useState<SeasonOption[]>([])
  const [selectedSeason, setSelectedSeason] = useState<SeasonOption | null>(null)
  const [items, setItems] = useState<SeasonAnime[]>([])
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')
  const [dayFilter, setDayFilter] = useState(-1)
  const [query, setQuery] = useState('')

  // Global cross-season search state
  const [globalMode, setGlobalMode] = useState(false)
  const [globalQuery, setGlobalQuery] = useState('')
  const [globalItems, setGlobalItems] = useState<SeasonAnime[]>([])
  const [globalLoading, setGlobalLoading] = useState(false)

  const [activeAnime, setActiveAnime] = useState<SeasonAnime | null>(null)
  const [detailLoading, setDetailLoading] = useState(false)
  const [detailData, setDetailData] = useState<BangumiDetailResp | null>(null)
  const [seasonNum, setSeasonNum] = useState(1)
  const [submitting, setSubmitting] = useState(false)

  const subByMikanId = new Map<string, Subscription>()
  for (const s of subs) {
    if (s.mikan_id) subByMikanId.set(s.mikan_id, s)
  }

  useEffect(() => {
    api
      .getSeasons()
      .then((res) => {
        setSeasons(res.options)
        setSelectedSeason(res.current)
      })
      .catch(() => {})
  }, [])

  useEffect(() => {
    if (!selectedSeason) return
    loadSeason(selectedSeason, false)
  }, [selectedSeason])

  useEffect(() => {
    if (!activeAnime) return
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') setActiveAnime(null)
    }
    window.addEventListener('keydown', onKeyDown)
    return () => window.removeEventListener('keydown', onKeyDown)
  }, [activeAnime])

  const loadSeason = async (opt: SeasonOption, force: boolean) => {
    setLoading(true)
    setError('')
    try {
      const res = await api.getSeasonAnime(opt.year, opt.season_str, force)
      setItems(res.items || [])
    } catch (e: unknown) {
      setError(e instanceof Error ? e.message : '番表加载失败，请检查网络或代理设置')
    } finally {
      setLoading(false)
    }
  }

  const runGlobalSearch = async () => {
    const kw = query.trim()
    if (!kw) {
      setGlobalMode(false)
      return
    }
    setGlobalMode(true)
    setGlobalQuery(kw)
    setGlobalLoading(true)
    setError('')
    try {
      const res = await api.searchAnime(kw)
      setGlobalItems(res.items || [])
    } catch (e: unknown) {
      setError(e instanceof Error ? e.message : '全站搜索失败，请检查代理或网络')
      setGlobalItems([])
    } finally {
      setGlobalLoading(false)
    }
  }

  const exitGlobalSearch = () => {
    setGlobalMode(false)
    setGlobalQuery('')
    setGlobalItems([])
    setQuery('')
    setError('')
  }

  const openDetail = async (anime: SeasonAnime) => {
    setActiveAnime(anime)
    setDetailData(null)
    const existing = subByMikanId.get(anime.mikan_id)
    setSeasonNum(existing?.season || 1)
    setDetailLoading(true)
    try {
      const res = await api.getBangumiDetail(anime.mikan_id)
      setDetailData(res)
      if (!existing) {
        const t = (res.bangumi?.name_cn || anime.title || '').toLowerCase()
        if (t.includes('第二季') || t.includes('第2季') || t.includes('season 2')) setSeasonNum(2)
        else if (t.includes('第三季') || t.includes('第3季') || t.includes('season 3')) setSeasonNum(3)
        else if (t.includes('第四季') || t.includes('第4季') || t.includes('season 4')) setSeasonNum(4)
      }
    } catch (e: unknown) {
      onToast(e instanceof Error ? e.message : '获取字幕组列表失败')
    } finally {
      setDetailLoading(false)
    }
  }

  const doSubscribe = async (sg?: SubgroupInfo) => {
    if (!activeAnime || !detailData) return
    const existing = subByMikanId.get(activeAnime.mikan_id)
    setSubmitting(true)
    try {
      const chosen = sg || pickBestSubgroup(detailData.detail.subgroups)
      const rssUrl = chosen
        ? chosen.rss_url
        : `https://mikanani.me/RSS/Bangumi?bangumiId=${activeAnime.mikan_id}`

      await api.createSub({
        upsert_by_mikan: Boolean(existing),
        mikan_id: activeAnime.mikan_id,
        bgm_id: detailData.bangumi?.id || detailData.detail.bgm_id || 0,
        title: detailData.bangumi?.name || activeAnime.title,
        title_cn: detailData.bangumi?.name_cn || activeAnime.title,
        cover_url: detailData.bangumi?.cover_url || activeAnime.cover_url,
        season: seasonNum,
        total_episodes: detailData.bangumi?.total_episodes || 0,
        weekday: activeAnime.weekday,
        subgroup_id: chosen?.subgroup_id || '',
        subgroup_name: chosen?.subgroup_name || '默认源',
        rss_url: rssUrl,
        status: existing?.status || 'watching',
        season_tag: globalMode ? '' : selectedSeason?.key || '',
        auto_download: existing?.auto_download || 'inherit',
        filter: existing?.filter || {
          use_global: true,
          include_keywords: [],
          exclude_keywords: [],
          preferred_lang: '',
          preferred_res: '',
          exclude_batch: true,
          exclude_specials: true,
        },
      })
      const name = detailData.bangumi?.name_cn || activeAnime.title
      onToast(
        existing
          ? `已将《${name}》切换为「${chosen?.subgroup_name || '默认源'}」`
          : `已订阅《${name}》`
      )
      setActiveAnime(null)
      onSubscribed()
    } catch (e: unknown) {
      onToast(e instanceof Error ? e.message : '操作失败')
    } finally {
      setSubmitting(false)
    }
  }

  const filtered = globalMode
    ? globalItems
    : items.filter((it) => {
        if (dayFilter !== -1) {
          if (dayFilter === 7) {
            if (it.weekday < 7) return false
          } else if (it.weekday !== dayFilter) {
            return false
          }
        }
        if (query.trim()) {
          return it.title.toLowerCase().includes(query.trim().toLowerCase())
        }
        return true
      })

  const activeExisting = activeAnime ? subByMikanId.get(activeAnime.mikan_id) : undefined
  const recommended = detailData ? pickBestSubgroup(detailData.detail.subgroups) : undefined
  const isBusy = globalMode ? globalLoading : loading

  return (
    <div className="space-y-5 pb-8">
      {/* Header */}
      <div className="flex flex-wrap items-center justify-between gap-3 pb-4 border-b border-white/[0.07]">
        <div>
          <h1 className="text-xl font-semibold text-white">新番</h1>
          <p className="text-xs text-zinc-400 mt-0.5">按季度浏览当季新番，或全站搜索任意年代老番</p>
        </div>

        <div className="flex items-center gap-2 flex-wrap">
          {!globalMode && (
            <select
              value={selectedSeason?.key || ''}
              onChange={(e) => {
                const found = seasons.find((s) => s.key === e.target.value)
                if (found) setSelectedSeason(found)
              }}
              className="field-select rounded-lg px-3 py-1.5 text-xs cursor-pointer"
            >
              {seasons.map((s) => (
                <option key={s.key} value={s.key}>
                  {s.label}
                </option>
              ))}
            </select>
          )}

          <div className="relative flex items-center gap-1.5">
            <div className="relative">
              <Search className="w-3.5 h-3.5 text-zinc-400 absolute left-3 top-1/2 -translate-y-1/2" />
              <input
                value={query}
                onChange={(e) => setQuery(e.target.value)}
                onKeyDown={(e) => {
                  if (e.key === 'Enter' && query.trim()) runGlobalSearch()
                }}
                placeholder="筛选当季 / 回车全站搜..."
                className="field-input rounded-lg pl-8 pr-3 py-1.5 text-xs w-52"
              />
            </div>
            <button
              onClick={runGlobalSearch}
              disabled={!query.trim() || globalLoading}
              className="flex items-center gap-1 px-3 py-1.5 rounded-lg bg-[#1A1C22] hover:bg-[#22252D] border border-white/[0.08] text-xs text-zinc-200 cursor-pointer disabled:opacity-45"
              title="在蜜柑全站搜索任意年代番剧"
            >
              <Globe className="w-3.5 h-3.5" />
              全站搜
            </button>
          </div>

          {!globalMode && (
            <button
              onClick={() => selectedSeason && loadSeason(selectedSeason, true)}
              className="p-2 rounded-lg bg-[#1A1C22] hover:bg-[#22252D] border border-white/[0.08] text-zinc-300 hover:text-white transition cursor-pointer"
              title="刷新番表"
            >
              <RefreshCw className={`w-3.5 h-3.5 ${loading ? 'animate-spin' : ''}`} />
            </button>
          )}
        </div>
      </div>

      {/* Mode bar: Global Search Banner OR Day Filter Pills */}
      {globalMode ? (
        <div className="flex items-center justify-between gap-3 px-3.5 py-2.5 rounded-xl bg-white/[0.04] border border-white/[0.08] text-xs">
          <div className="flex items-center gap-2 text-zinc-300">
            <Globe className="w-3.5 h-3.5 text-sky-300" />
            <span>
              全站搜索「<strong className="text-white">{globalQuery}</strong>」的结果，共 {filtered.length} 部
            </span>
          </div>
          <button
            onClick={exitGlobalSearch}
            className="px-2.5 py-1 rounded-md bg-white/[0.08] hover:bg-white/[0.14] text-zinc-200 cursor-pointer"
          >
            返回当季番表
          </button>
        </div>
      ) : (
        <div className="flex items-center gap-1.5 flex-wrap">
          {DAY_TABS.map((d) => (
            <button
              key={d.id}
              onClick={() => setDayFilter(d.id)}
              className={`px-3 py-1.5 rounded-lg text-xs font-medium transition cursor-pointer ${
                dayFilter === d.id
                  ? 'btn-primary font-semibold'
                  : 'bg-[#16181D] text-zinc-400 hover:text-zinc-100 hover:bg-white/[0.07] border border-white/[0.06]'
              }`}
            >
              {d.label}
            </button>
          ))}
          <span className="ml-auto text-xs text-zinc-500 tabular-nums">共 {filtered.length} 部</span>
        </div>
      )}

      {/* Content */}
      {isBusy ? (
        <div className="grid grid-cols-2 sm:grid-cols-3 lg:grid-cols-5 xl:grid-cols-6 gap-4">
          {Array.from({ length: 12 }).map((_, i) => (
            <div key={i} className="rounded-xl overflow-hidden bg-white/[0.04] animate-pulse">
              <div className="aspect-[3/4] bg-white/[0.04]" />
              <div className="p-2.5 h-11" />
            </div>
          ))}
        </div>
      ) : error ? (
        <div className="surface-card rounded-2xl p-10 text-center space-y-3">
          <div className="text-rose-300 text-sm font-medium">{error}</div>
          <p className="text-xs text-zinc-400">
            如使用本地代理，请确认系统代理已开启，或在「设置 → 下载引擎」中配置代理地址。
          </p>
          <button
            onClick={() => (globalMode ? runGlobalSearch() : selectedSeason && loadSeason(selectedSeason, true))}
            className="px-4 py-2 rounded-lg btn-primary text-xs font-semibold cursor-pointer"
          >
            重试
          </button>
        </div>
      ) : filtered.length === 0 ? (
        <div className="surface-card rounded-2xl p-12 text-center space-y-2">
          <Tv className="w-7 h-7 text-zinc-500 mx-auto" />
          <div className="text-sm text-zinc-300">没有找到匹配的番剧</div>
          {!globalMode && query.trim() && (
            <button
              onClick={runGlobalSearch}
              className="mt-2 px-4 py-1.5 rounded-lg btn-primary text-xs font-semibold cursor-pointer"
            >
              去全站搜「{query.trim()}」
            </button>
          )}
        </div>
      ) : (
        <div className="grid grid-cols-2 sm:grid-cols-3 lg:grid-cols-5 xl:grid-cols-6 gap-4">
          {filtered.map((anime) => {
            const isSubbed = subByMikanId.has(anime.mikan_id)
            return (
              <div
                key={anime.mikan_id}
                onClick={() => openDetail(anime)}
                className="group surface-card rounded-xl overflow-hidden cursor-pointer hover:border-white/25 hover:-translate-y-0.5 transition duration-200 flex flex-col"
              >
                <div className="relative aspect-[3/4] bg-zinc-900 overflow-hidden">
                  <img
                    src={coverSrc(anime.cover_url)}
                    alt={anime.title}
                    loading="lazy"
                    className="w-full h-full object-cover group-hover:scale-105 transition duration-500"
                  />
                  <div className="absolute inset-0 bg-gradient-to-t from-black/80 via-transparent to-transparent" />
                  <div className="poster-badge absolute top-2 left-2 px-2 py-0.5 rounded-md bg-black/65 backdrop-blur-sm text-[11px] text-zinc-100">
                    {WEEKDAY_NAMES[anime.weekday] || (globalMode ? '全站' : '新番')}
                  </div>
                  {isSubbed && (
                    <div className="poster-badge absolute top-2 right-2 px-2 py-0.5 rounded-md bg-emerald-600/90 text-[11px] font-medium text-white flex items-center gap-1">
                      <Check className="w-3 h-3" /> 已订阅
                    </div>
                  )}
                  <div className="absolute bottom-2 left-2 right-2 opacity-0 group-hover:opacity-100 transition">
                    <span className="block w-full py-1.5 rounded-lg btn-primary text-center text-xs font-semibold shadow">
                      {isSubbed ? '切换字幕组' : '订阅'}
                    </span>
                  </div>
                </div>
                <div className="p-2.5">
                  <div className="text-xs font-medium text-zinc-100 line-clamp-2 leading-relaxed">{anime.title}</div>
                </div>
              </div>
            )
          })}
        </div>
      )}

      {/* Detail & Subgroup Picker Modal */}
      {activeAnime && (
        <div
          onClick={() => setActiveAnime(null)}
          className="fixed inset-0 z-50 flex items-center justify-center bg-black/70 backdrop-blur-sm p-5"
        >
          <div
            onClick={(e) => e.stopPropagation()}
            className="w-full max-w-2xl max-h-[84vh] flex flex-col rounded-2xl bg-[#14161A] border border-white/[0.1] shadow-2xl overflow-hidden"
          >
            {/* Header */}
            <div className="p-5 pb-4 flex gap-4 border-b border-white/[0.08] relative">
              <button
                onClick={() => setActiveAnime(null)}
                className="absolute top-4 right-4 p-1.5 rounded-lg bg-white/[0.05] hover:bg-white/[0.1] text-zinc-400 hover:text-white cursor-pointer"
              >
                <X className="w-4 h-4" />
              </button>
              <img
                src={coverSrc(detailData?.bangumi?.cover_url || activeAnime.cover_url)}
                alt={activeAnime.title}
                className="w-20 h-28 object-cover rounded-xl bg-zinc-900 shrink-0"
              />
              <div className="min-w-0 flex-1 pr-7">
                <h3 className="text-lg font-semibold text-white leading-snug">
                  {detailData?.bangumi?.name_cn || activeAnime.title}
                </h3>
                {detailData?.bangumi?.name && detailData.bangumi.name !== detailData.bangumi.name_cn && (
                  <p className="text-xs text-zinc-400 mt-0.5 truncate">{detailData.bangumi.name}</p>
                )}
                <div className="flex items-center gap-2 mt-2.5 flex-wrap text-xs">
                  <span className="px-2 py-0.5 rounded-md bg-white/[0.07] text-zinc-200">
                    {WEEKDAY_NAMES[activeAnime.weekday] || '连载'}
                  </span>
                  {detailData?.bangumi?.score ? (
                    <span className="inline-flex items-center gap-1 px-2 py-0.5 rounded-md bg-amber-500/15 text-amber-300">
                      <Star className="w-3 h-3 fill-amber-300" />
                      {detailData.bangumi.score.toFixed(1)}
                    </span>
                  ) : null}
                  {detailData?.bangumi?.total_episodes ? (
                    <span className="px-2 py-0.5 rounded-md bg-white/[0.07] text-zinc-300">
                      全 {detailData.bangumi.total_episodes} 集
                    </span>
                  ) : null}
                  {activeExisting && (
                    <span className="px-2 py-0.5 rounded-md bg-emerald-500/15 text-emerald-300">
                      当前源：{activeExisting.subgroup_name || '默认源'}
                    </span>
                  )}
                  <label className="inline-flex items-center gap-1.5 text-zinc-300 ml-auto">
                    季数
                    <input
                      type="number"
                      min={1}
                      max={20}
                      value={seasonNum}
                      onChange={(e) => setSeasonNum(Math.max(1, Number(e.target.value) || 1))}
                      className="w-14 field-input rounded-md px-2 py-0.5 text-center text-xs"
                    />
                  </label>
                </div>
                {detailData?.bangumi?.summary && (
                  <p className="text-xs text-zinc-400 mt-2 line-clamp-2 leading-relaxed">
                    {detailData.bangumi.summary}
                  </p>
                )}
              </div>
            </div>

            {/* Subgroups list */}
            <div className="p-5 overflow-y-auto flex-1 space-y-3.5">
              {detailLoading ? (
                <div className="py-12 flex flex-col items-center gap-2 text-zinc-400 text-xs">
                  <Loader2 className="w-5 h-5 animate-spin text-zinc-300" />
                  正在获取字幕组...
                </div>
              ) : !detailData || detailData.detail.subgroups.length === 0 ? (
                <div className="py-10 text-center space-y-3">
                  <Tv className="w-7 h-7 text-zinc-500 mx-auto" />
                  <p className="text-xs text-zinc-300">暂无字幕组发布</p>
                  <button
                    disabled={submitting}
                    onClick={() => doSubscribe()}
                    className="px-4 py-2 rounded-lg btn-primary text-xs font-semibold cursor-pointer disabled:opacity-50"
                  >
                    {activeExisting ? '保留默认源' : '先加入订阅'}
                  </button>
                </div>
              ) : (
                <>
                  {recommended && !activeExisting && (
                    <div className="p-3.5 rounded-xl bg-white/[0.04] border border-white/[0.1] flex items-center justify-between gap-4">
                      <div className="min-w-0">
                        <div className="text-xs font-semibold text-white">推荐字幕组</div>
                        <p className="text-xs text-zinc-400 mt-0.5 truncate">{recommended.subgroup_name}</p>
                      </div>
                      <button
                        disabled={submitting}
                        onClick={() => doSubscribe(recommended)}
                        className="px-4 py-1.5 rounded-lg btn-primary text-xs font-semibold shrink-0 transition cursor-pointer disabled:opacity-50"
                      >
                        {submitting ? '添加中...' : '订阅'}
                      </button>
                    </div>
                  )}

                  <div className="text-xs text-zinc-400">
                    全部字幕组（{detailData.detail.subgroups.length}）
                    {activeExisting && <span className="ml-2 text-zinc-500">点击其他字幕组将原地切换，不重复新建</span>}
                  </div>
                  <div className="space-y-2">
                    {detailData.detail.subgroups.map((sg) => {
                      const isCurrent =
                        activeExisting &&
                        (activeExisting.subgroup_id === sg.subgroup_id || activeExisting.rss_url === sg.rss_url)
                      return (
                        <div
                          key={sg.subgroup_id}
                          className={`p-3 rounded-xl border flex items-center justify-between gap-3 transition ${
                            isCurrent
                              ? 'bg-emerald-500/10 border-emerald-400/30'
                              : 'bg-white/[0.03] hover:bg-white/[0.06] border-white/[0.07]'
                          }`}
                        >
                          <div className="min-w-0 flex-1">
                            <div className="flex items-center gap-1.5 flex-wrap">
                              <span className="font-medium text-xs text-white">{sg.subgroup_name}</span>
                              {isCurrent && (
                                <span className="px-1.5 py-0.5 rounded bg-emerald-500/20 text-emerald-300 text-[11px] font-medium">
                                  当前使用
                                </span>
                              )}
                              {sg.latest_ep && (
                                <span className="px-1.5 py-0.5 rounded bg-sky-500/15 text-sky-300 text-[11px]">
                                  更至第 {sg.latest_ep} 集
                                </span>
                              )}
                              {sg.sample_tags.map((tag) => (
                                <span key={tag} className="px-1.5 py-0.5 rounded bg-white/[0.06] text-zinc-300 text-[11px]">
                                  {tag}
                                </span>
                              ))}
                            </div>
                            {sg.latest_title && (
                              <div className="text-[11px] text-zinc-500 truncate mt-1">{sg.latest_title}</div>
                            )}
                          </div>
                          {isCurrent ? (
                            <span className="px-3 py-1.5 rounded-lg bg-white/[0.06] text-emerald-300 text-xs font-medium shrink-0">
                              已选中
                            </span>
                          ) : (
                            <button
                              disabled={submitting}
                              onClick={() => doSubscribe(sg)}
                              className="flex items-center gap-1 px-3 py-1.5 rounded-lg bg-white/[0.08] hover:bg-white/[0.14] text-zinc-100 text-xs font-medium shrink-0 transition cursor-pointer disabled:opacity-50"
                            >
                              {activeExisting ? <ArrowLeftRight className="w-3.5 h-3.5" /> : <Plus className="w-3.5 h-3.5" />}
                              {activeExisting ? '切换' : '订阅'}
                            </button>
                          )}
                        </div>
                      )
                    })}
                  </div>
                </>
              )}
            </div>
          </div>
        </div>
      )}
    </div>
  )
}

function pickBestSubgroup(list: SubgroupInfo[]): SubgroupInfo | undefined {
  if (!list.length) return undefined
  const preferredNames = ['LoliHouse', 'Sakurato', '喵萌奶茶屋', 'ANi', '北宇治字幕组', '桜都字幕组', '幻樱字幕组', '云光字幕组']
  for (const name of preferredNames) {
    const found = list.find((s) => s.subgroup_name.toLowerCase().includes(name.toLowerCase()))
    if (found) return found
  }
  return [...list].sort((a, b) => b.release_count - a.release_count)[0]
}
