import { useCallback, useEffect, useRef, useState } from 'react'
import {
  LayoutGrid,
  Compass,
  BookmarkCheck,
  DownloadCloud,
  History as HistoryIcon,
  Settings as SettingsIcon,
  RefreshCw,
} from 'lucide-react'
import { api, AppStatus, ArchiveRecord, Episode, formatSpeed, Settings as SettingsType, Subscription } from './api'
import { OnboardingModal } from './components/OnboardingModal'
import { Dashboard } from './pages/Dashboard'
import { Discover } from './pages/Discover'
import { Subscriptions } from './pages/Subscriptions'
import { Downloads } from './pages/Downloads'
import { History } from './pages/History'
import { Settings } from './pages/Settings'

export type NavTab = 'dashboard' | 'discover' | 'subscriptions' | 'downloads' | 'history' | 'settings'

const NAV_ITEMS: { id: NavTab; label: string; icon: typeof LayoutGrid }[] = [
  { id: 'dashboard', label: '概览', icon: LayoutGrid },
  { id: 'discover', label: '新番', icon: Compass },
  { id: 'subscriptions', label: '订阅', icon: BookmarkCheck },
  { id: 'downloads', label: '下载', icon: DownloadCloud },
  { id: 'history', label: '归档', icon: HistoryIcon },
  { id: 'settings', label: '设置', icon: SettingsIcon },
]

export function App() {
  const [tab, setTab] = useState<NavTab>('dashboard')
  const [status, setStatus] = useState<AppStatus | null>(null)
  const [settings, setSettings] = useState<SettingsType | null>(null)
  const [subs, setSubs] = useState<Subscription[]>([])
  const [downloads, setDownloads] = useState<Episode[]>([])
  const [history, setHistory] = useState<ArchiveRecord[]>([])
  const [toast, setToast] = useState<string>('')

  const toastTimerRef = useRef<number | null>(null)
  const loadingAllRef = useRef(false)

  const showToast = useCallback((msg: string) => {
    setToast(msg)
    if (toastTimerRef.current !== null) {
      window.clearTimeout(toastTimerRef.current)
    }
    toastTimerRef.current = window.setTimeout(() => {
      setToast('')
      toastTimerRef.current = null
    }, 3000)
  }, [])

  useEffect(() => {
    return () => {
      if (toastTimerRef.current !== null) {
        window.clearTimeout(toastTimerRef.current)
      }
    }
  }, [])

  const loadAll = useCallback(async () => {
    if (loadingAllRef.current) return
    loadingAllRef.current = true
    try {
      const [st, cfg, sb, dl, hi] = await Promise.all([
        api.getStatus(),
        api.getSettings(),
        api.listSubs('all'),
        api.listDownloads(),
        api.listHistory(),
      ])
      setStatus(st)
      setSettings(cfg)
      setSubs(sb)
      setDownloads(dl)
      setHistory(hi)
    } catch {
      // 轮询期间网络瞬断时不覆盖已有状态
    } finally {
      loadingAllRef.current = false
    }
  }, [])

  const loadLiveStatus = useCallback(async () => {
    try {
      const [st, dl] = await Promise.all([api.getStatus(), api.listDownloads()])
      setStatus(st)
      setDownloads(dl)
    } catch {
      // 忽略瞬时轮询错误
    }
  }, [])

  useEffect(() => {
    const mode = settings?.theme || 'system'
    const mq = window.matchMedia('(prefers-color-scheme: dark)')
    const apply = () => {
      const isDark = mode === 'dark' || (mode === 'system' && mq.matches)
      const root = document.documentElement
      root.classList.toggle('dark', isDark)
      root.classList.toggle('light', !isDark)
      api.syncTitleBarTheme(isDark).catch(() => {})
    }
    apply()
    mq.addEventListener('change', apply)
    return () => mq.removeEventListener('change', apply)
  }, [settings?.theme])

  useEffect(() => {
    loadAll()
    const es = new EventSource('/api/events')
    es.onmessage = (ev) => {
      if (ev.data === 'downloads') {
        loadLiveStatus()
      } else if (ev.data === 'archived' || ev.data === 'refresh') {
        loadAll()
      }
    }
    const timer = window.setInterval(loadLiveStatus, 5000)
    return () => {
      es.close()
      window.clearInterval(timer)
    }
  }, [loadAll, loadLiveStatus])

  const activeDownloadCount = downloads.filter((d) => d.status === 'downloading' || d.status === 'pending').length

  const triggerCheck = async () => {
    try {
      await api.checkAllNow()
      showToast('已开始检查更新')
      window.setTimeout(loadAll, 1200)
    } catch (e: unknown) {
      showToast(e instanceof Error ? e.message : '检查更新失败')
    }
  }

  return (
    <div className="h-screen w-screen flex bg-[#0D0E11] text-zinc-100 select-none overflow-hidden">
      {/* Sidebar */}
      <aside className="w-52 shrink-0 border-r border-white/[0.07] bg-[#111216] flex flex-col justify-between p-3">
        <div className="space-y-5">
          {/* Brand */}
          <div className="flex items-center gap-2.5 px-2 pt-1">
            <img src="/logo.png" alt="AniCatcher" className="w-7 h-7 rounded-lg ring-1 ring-white/10" />
            <div className="min-w-0">
              <div className="font-semibold text-[13.5px] tracking-tight text-white leading-tight">AniCatcher</div>
              <div className="text-[11px] text-zinc-500 leading-tight mt-0.5">番剧订阅</div>
            </div>
          </div>

          {/* Navigation */}
          <nav className="space-y-0.5">
            {NAV_ITEMS.map((item) => {
              const Icon = item.icon
              const active = tab === item.id
              return (
                <button
                  key={item.id}
                  onClick={() => setTab(item.id)}
                  className={`w-full flex items-center justify-between px-3 py-2 rounded-lg text-[13px] font-medium transition cursor-pointer ${
                    active
                      ? 'bg-white/[0.09] text-white'
                      : 'text-zinc-400 hover:text-zinc-100 hover:bg-white/[0.04]'
                  }`}
                >
                  <span className="flex items-center gap-2.5">
                    <Icon className="w-4 h-4 opacity-85" />
                    {item.label}
                  </span>
                  {item.id === 'downloads' && activeDownloadCount > 0 && (
                    <span className="px-1.5 py-0.5 rounded-md bg-white/[0.12] text-[11px] font-medium text-white">
                      {activeDownloadCount}
                    </span>
                  )}
                </button>
              )
            })}
          </nav>
        </div>

        {/* Engine status */}
        <div className="rounded-xl bg-[#16181D] border border-white/[0.06] p-3 space-y-2">
          <div className="flex items-center justify-between text-xs">
            <span className="text-zinc-500">引擎状态</span>
            <span className="flex items-center gap-1.5 text-zinc-200 font-medium">
              <span className={`w-1.5 h-1.5 rounded-full ${status?.aria2_running ? 'bg-emerald-400' : 'bg-amber-400'}`} />
              {status?.aria2_running ? '运行中' : '未就绪'}
            </span>
          </div>
          <div className="flex items-center justify-between text-xs">
            <span className="text-zinc-500">下载速度</span>
            <span className="text-zinc-300 font-mono">{formatSpeed(status?.download_speed ?? 0)}</span>
          </div>
          {typeof status?.disk_free_gb === 'number' && status.disk_total_gb ? (
            <div className="flex items-center justify-between text-xs">
              <span className="text-zinc-500">磁盘剩余</span>
              <span className={`font-mono ${status.disk_low ? 'text-amber-300 font-medium' : 'text-zinc-300'}`}>
                {status.disk_free_gb.toFixed(1)} GB
              </span>
            </div>
          ) : null}
          <button
            onClick={triggerCheck}
            disabled={status?.checking}
            className="w-full mt-1 flex items-center justify-center gap-1.5 py-1.5 rounded-lg bg-white/[0.05] hover:bg-white/[0.1] text-[11.5px] text-zinc-300 transition cursor-pointer disabled:opacity-50"
          >
            <RefreshCw className={`w-3 h-3 ${status?.checking ? 'animate-spin' : ''}`} />
            {status?.checking ? '检查中...' : '检查更新'}
          </button>
        </div>
      </aside>

      {/* Main Content */}
      <main className="flex-1 overflow-y-auto px-8 py-7 select-text">
        <div className="max-w-6xl mx-auto">
          {tab === 'dashboard' && (
            <Dashboard
              status={status}
              subs={subs}
              settings={settings}
              onNavigate={setTab}
              onRefresh={loadAll}
              onToast={showToast}
            />
          )}
          {tab === 'discover' && <Discover subs={subs} onSubscribed={loadAll} onToast={showToast} />}
          {tab === 'subscriptions' && <Subscriptions subs={subs} onRefresh={loadAll} onToast={showToast} />}
          {tab === 'downloads' && <Downloads downloads={downloads} subs={subs} onRefresh={loadAll} onToast={showToast} />}
          {tab === 'history' && <History history={history} onRefresh={loadAll} onToast={showToast} />}
          {tab === 'settings' && settings && (
            <Settings
              settings={settings}
              onSaved={(s) => {
                setSettings(s)
                loadAll()
              }}
              onToast={showToast}
            />
          )}
        </div>
      </main>

      {/* First-run setup */}
      {settings && !settings.onboarded && (
        <OnboardingModal
          settings={settings}
          onComplete={(saved) => {
            setSettings(saved)
            setTab('discover')
            showToast('设置已保存')
          }}
        />
      )}

      {/* Toast */}
      {toast && (
        <div className="fixed bottom-6 right-6 z-50 px-4 py-2.5 rounded-xl bg-[#1C1F26] border border-white/[0.12] text-xs font-medium text-zinc-100 shadow-2xl">
          {toast}
        </div>
      )}
    </div>
  )
}
