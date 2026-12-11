import { useState } from 'react'
import { Compass, FolderOpen, RefreshCw, CheckCircle2, PauseCircle, Calendar, HardDrive, Eye } from 'lucide-react'
import { api, AppStatus, coverSrc, formatSpeed, Settings, Subscription, WEEKDAY_NAMES } from '../api'
import type { NavTab } from '../App'

interface Props {
  status: AppStatus | null
  subs: Subscription[]
  settings: Settings | null
  onNavigate: (tab: NavTab) => void
  onRefresh: () => void
  onToast: (msg: string) => void
}

const WEEK_ORDER = [1, 2, 3, 4, 5, 6, 0]

export function Dashboard({ status, subs, onNavigate, onRefresh, onToast }: Props) {
  const [showWeekCalendar, setShowWeekCalendar] = useState(true)
  const watching = subs.filter((s) => s.status === 'watching')
  const todayWeekday = new Date().getDay()
  const todaySubs = watching.filter((s) => s.weekday === todayWeekday)

  const handleCheckNow = async () => {
    try {
      await api.checkAllNow()
      onToast('已开始检查更新')
      window.setTimeout(onRefresh, 1200)
    } catch (e: unknown) {
      onToast(e instanceof Error ? e.message : '检查更新失败')
    }
  }

  const openAnimeFolder = async (sub: Subscription) => {
    try {
      await api.openSubFolder(sub.id)
    } catch (e: unknown) {
      onToast(e instanceof Error ? e.message : '打开目录失败')
    }
  }

  const toggleStatus = async (sub: Subscription, nextStatus: 'watching' | 'completed' | 'paused') => {
    try {
      await api.updateSubStatus(sub.id, nextStatus)
      onToast(nextStatus === 'completed' ? `已标记《${sub.title_cn || sub.title}》为完结` : '状态已更新')
      onRefresh()
    } catch (e: unknown) {
      onToast(e instanceof Error ? e.message : '更新状态失败')
    }
  }

  return (
    <div className="space-y-6 pb-8">
      {/* Header */}
      <div className="flex flex-wrap items-center justify-between gap-4 pb-5 border-b border-white/[0.07]">
        <div>
          <div className="inline-flex items-center gap-1.5 text-xs text-zinc-400 mb-1">
            <Calendar className="w-3.5 h-3.5" />
            <span>{status?.current_season?.label || '当季'}</span>
            <span>·</span>
            <span>今日{WEEKDAY_NAMES[todayWeekday]}</span>
          </div>
          <h1 className="text-xl font-semibold tracking-tight text-white">概览</h1>
        </div>
        <div className="flex items-center gap-2">
          <button
            onClick={handleCheckNow}
            disabled={status?.checking}
            className="flex items-center gap-1.5 px-3.5 py-2 rounded-lg bg-[#1A1C22] hover:bg-[#22252D] text-zinc-200 text-xs font-medium border border-white/[0.08] transition cursor-pointer disabled:opacity-50"
          >
            <RefreshCw className={`w-3.5 h-3.5 ${status?.checking ? 'animate-spin' : ''}`} />
            {status?.checking ? '检查中...' : '检查更新'}
          </button>
          <button
            onClick={() => onNavigate('discover')}
            className="flex items-center gap-1.5 px-4 py-2 rounded-lg btn-primary text-xs font-semibold transition cursor-pointer"
          >
            <Compass className="w-3.5 h-3.5" />
            浏览新番
          </button>
        </div>
      </div>

      {/* Low disk banner */}
      {status?.disk_low && (
        <div className="rounded-xl px-4 py-3 bg-amber-500/12 border border-amber-400/25 flex items-center justify-between gap-3 text-xs">
          <div className="flex items-center gap-2 text-amber-300">
            <HardDrive className="w-4 h-4 shrink-0" />
            <span>
              下载目录剩余空间仅 {status.disk_free_gb?.toFixed(1)} GB，自动下载已触发保护暂停，请及时清理磁盘。
            </span>
          </div>
          <button
            onClick={() => onNavigate('settings')}
            className="px-2.5 py-1 rounded-md bg-white/[0.08] hover:bg-white/[0.14] text-zinc-200 shrink-0 cursor-pointer"
          >
            去调整阈值
          </button>
        </div>
      )}

      {/* Stats Strip */}
      <div className="grid grid-cols-2 lg:grid-cols-4 gap-3.5">
        {[
          { label: '在追番剧', value: `${status?.watching_count ?? watching.length}`, sub: `今日放送 ${todaySubs.length} 部` },
          { label: '已完结', value: `${status?.completed_count ?? 0}`, sub: status?.paused_count ? `${status.paused_count} 部已暂停` : '跨季持久化保留' },
          {
            label: '下载速度',
            value: formatSpeed(status?.download_speed ?? 0),
            sub: status?.num_active ? `${status.num_active} 个任务进行中` : '空闲',
          },
          {
            label: '磁盘可用空间',
            value: status?.disk_total_gb ? `${(status.disk_free_gb ?? 0).toFixed(1)} GB` : '--',
            sub: status?.disk_total_gb ? `共 ${status.disk_total_gb.toFixed(0)} GB` : '读取中',
          },
        ].map((card, i) => (
          <div key={i} className="surface-card rounded-xl p-4">
            <div className="text-xs text-zinc-500">{card.label}</div>
            <div className="text-xl font-semibold mt-1 text-zinc-100 tabular-nums">{card.value}</div>
            {card.sub && <div className="text-[11px] text-zinc-500 mt-0.5">{card.sub}</div>}
          </div>
        ))}
      </div>

      {/* 7-Day Weekly Schedule */}
      {watching.length > 0 && (
        <section className="space-y-3">
          <div className="flex items-center justify-between">
            <h2 className="text-sm font-semibold text-white flex items-center gap-2">
              <span className="w-1.5 h-1.5 rounded-full bg-emerald-400" />
              每周追番排期
            </h2>
            <button
              onClick={() => setShowWeekCalendar((v) => !v)}
              className="text-xs text-zinc-400 hover:text-white transition cursor-pointer"
            >
              {showWeekCalendar ? '收起周历' : '展开周历'}
            </button>
          </div>

          {showWeekCalendar && (
            <div className="grid grid-cols-2 sm:grid-cols-4 lg:grid-cols-7 gap-2.5">
              {WEEK_ORDER.map((day) => {
                const isToday = day === todayWeekday
                const daySubs = watching.filter((s) => s.weekday === day)
                return (
                  <div
                    key={day}
                    className={`rounded-xl p-2.5 border flex flex-col gap-2 min-h-[110px] ${
                      isToday
                        ? 'bg-white/[0.06] border-white/35'
                        : 'surface-card'
                    }`}
                  >
                    <div className="flex items-center justify-between text-xs pb-1.5 border-b border-white/[0.06]">
                      <span className={`font-semibold ${isToday ? 'text-white' : 'text-zinc-300'}`}>
                        {WEEKDAY_NAMES[day]}
                      </span>
                      {isToday ? (
                        <span className="px-1.5 py-0.5 rounded bg-emerald-500/20 text-emerald-300 text-[10px] font-medium">
                          今天
                        </span>
                      ) : (
                        <span className="text-[11px] text-zinc-500 tabular-nums">{daySubs.length}</span>
                      )}
                    </div>
                    {daySubs.length === 0 ? (
                      <div className="flex-1 flex items-center justify-center text-[11px] text-zinc-500">无更新</div>
                    ) : (
                      <div className="space-y-1.5">
                        {daySubs.map((sub) => (
                          <button
                            key={sub.id}
                            onClick={() => openAnimeFolder(sub)}
                            title={`${sub.title_cn || sub.title}（点击打开目录）`}
                            className="w-full text-left p-1.5 rounded-lg bg-white/[0.04] hover:bg-white/[0.1] transition cursor-pointer"
                          >
                            <div className="text-[11.5px] font-medium text-zinc-100 truncate">
                              {sub.title_cn || sub.title}
                            </div>
                            <div className="text-[10.5px] text-zinc-400 mt-0.5 flex items-center justify-between">
                              <span className="truncate">{sub.latest_episode ? `EP ${sub.latest_episode}` : '待更'}</span>
                              {sub.watched_episode > 0 && (
                                <span className="text-sky-300 shrink-0 ml-1">看{sub.watched_episode}</span>
                              )}
                            </div>
                          </button>
                        ))}
                      </div>
                    )}
                  </div>
                )
              })}
            </div>
          )}
        </section>
      )}

      {/* Watching Grid */}
      <section className="space-y-3">
        <div className="flex items-center justify-between">
          <h2 className="text-sm font-semibold text-white">在追列表</h2>
          {watching.length > 0 && (
            <button
              onClick={() => onNavigate('subscriptions')}
              className="text-xs text-zinc-400 hover:text-white transition cursor-pointer"
            >
              管理全部 →
            </button>
          )}
        </div>

        {watching.length === 0 ? (
          <div className="surface-card rounded-2xl p-12 text-center">
            <div className="w-12 h-12 rounded-xl bg-white/[0.05] border border-white/[0.08] flex items-center justify-center mx-auto mb-3.5">
              <Compass className="w-6 h-6 text-zinc-400" />
            </div>
            <h3 className="text-sm font-semibold text-white">暂无在追番剧</h3>
            <p className="text-xs text-zinc-400 mt-1.5">前往「新番」页按季度浏览或全站搜番订阅。</p>
            <button
              onClick={() => onNavigate('discover')}
              className="mt-4 inline-flex items-center gap-1.5 px-4 py-2 rounded-lg btn-primary text-xs font-semibold cursor-pointer"
            >
              <Compass className="w-3.5 h-3.5" />
              浏览新番
            </button>
          </div>
        ) : (
          <div className="grid grid-cols-2 sm:grid-cols-3 lg:grid-cols-4 xl:grid-cols-5 gap-4">
            {watching.map((sub) => {
              const pct =
                sub.total_episodes > 0
                  ? Math.min(100, Math.round((sub.downloaded_count / sub.total_episodes) * 100))
                  : 0
              return (
                <div
                  key={sub.id}
                  className="group surface-card rounded-xl overflow-hidden flex flex-col hover:border-white/25 transition"
                >
                  <div className="relative aspect-[3/4] bg-zinc-900 overflow-hidden">
                    <img
                      src={coverSrc(sub.cover_url)}
                      alt={sub.title_cn || sub.title}
                      className="w-full h-full object-cover group-hover:scale-105 transition duration-500"
                    />
                    <div className="absolute inset-0 bg-gradient-to-t from-black/85 via-black/15 to-transparent" />
                    <div className="poster-badge absolute top-2 left-2 px-2 py-0.5 rounded-md bg-black/65 backdrop-blur-sm text-[11px] text-zinc-100">
                      {WEEKDAY_NAMES[sub.weekday] || '连载'} · S{String(sub.season).padStart(2, '0')}
                    </div>
                    {sub.latest_episode && (
                      <div className="poster-badge absolute top-2 right-2 px-2 py-0.5 rounded-md bg-black/70 backdrop-blur-sm text-[11px] font-medium text-white">
                        EP {sub.latest_episode}
                      </div>
                    )}
                    <div className="absolute bottom-2.5 left-2.5 right-2.5">
                      <div className="poster-title font-medium text-xs text-white line-clamp-2 leading-snug">
                        {sub.title_cn || sub.title}
                      </div>
                    </div>
                  </div>

                  <div className="p-3 space-y-2.5 flex-1 flex flex-col justify-between">
                    <div>
                      <div className="flex items-center justify-between text-[11.5px] text-zinc-400">
                        <span className="truncate">{sub.subgroup_name || '默认源'}</span>
                        <span className="tabular-nums shrink-0 ml-2">
                          {sub.downloaded_count}
                          {sub.total_episodes > 0 ? `/${sub.total_episodes}` : ' 集'}
                        </span>
                      </div>
                      {sub.watched_episode > 0 && (
                        <div className="flex items-center gap-1 text-[11px] text-sky-300 mt-0.5">
                          <Eye className="w-3 h-3" />
                          <span>已看至第 {sub.watched_episode} 集</span>
                        </div>
                      )}
                      {sub.total_episodes > 0 && (
                        <div className="h-1 rounded-full bg-white/[0.08] mt-1.5 overflow-hidden">
                          <div className="h-full rounded-full bg-zinc-100" style={{ width: `${pct}%` }} />
                        </div>
                      )}
                    </div>

                    <div className="flex items-center gap-1.5">
                      <button
                        onClick={() => openAnimeFolder(sub)}
                        className="flex-1 flex items-center justify-center gap-1.5 py-1.5 rounded-lg bg-white/[0.06] hover:bg-white/[0.12] text-xs text-zinc-200 transition cursor-pointer"
                      >
                        <FolderOpen className="w-3.5 h-3.5" />
                        打开目录
                      </button>
                      <button
                        onClick={() => toggleStatus(sub, 'completed')}
                        title="标记为完结"
                        className="p-1.5 rounded-lg bg-white/[0.05] hover:bg-emerald-500/20 text-zinc-400 hover:text-emerald-300 transition cursor-pointer"
                      >
                        <CheckCircle2 className="w-3.5 h-3.5" />
                      </button>
                      <button
                        onClick={() => toggleStatus(sub, 'paused')}
                        title="暂停订阅"
                        className="p-1.5 rounded-lg bg-white/[0.05] hover:bg-amber-500/20 text-zinc-400 hover:text-amber-300 transition cursor-pointer"
                      >
                        <PauseCircle className="w-3.5 h-3.5" />
                      </button>
                    </div>
                  </div>
                </div>
              )
            })}
          </div>
        )}
      </section>
    </div>
  )
}
