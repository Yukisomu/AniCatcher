import { useEffect, useState } from 'react'
import {
  Pause,
  Play,
  Trash2,
  FolderOpen,
  PlayCircle,
  DownloadCloud,
  Eraser,
  RotateCcw,
  Archive,
  Magnet,
  FileUp,
  X,
} from 'lucide-react'
import { api, Episode, formatBytes, formatSpeed, Subscription } from '../api'

interface Props {
  downloads: Episode[]
  subs: Subscription[]
  onRefresh: () => void
  onToast: (msg: string) => void
}

type DownloadFilter = 'all' | 'active' | 'done'

const STATUS_MAP: Record<string, { label: string; cls: string }> = {
  downloading: { label: '下载中', cls: 'bg-sky-500/15 text-sky-300' },
  pending: { label: '排队中', cls: 'bg-white/[0.08] text-zinc-300' },
  paused: { label: '已暂停', cls: 'bg-amber-500/15 text-amber-300' },
  completed: { label: '归档中', cls: 'bg-white/[0.08] text-zinc-200' },
  archived: { label: '已归档', cls: 'bg-emerald-500/15 text-emerald-300' },
  archive_failed: { label: '归档失败', cls: 'bg-amber-500/15 text-amber-300' },
  failed: { label: '下载失败', cls: 'bg-rose-500/15 text-rose-300' },
}

function formatETA(ep: Episode): string {
  if (ep.status !== 'downloading' || !ep.speed || ep.speed <= 0 || !ep.size_bytes) return ''
  const remain = ep.size_bytes - (ep.completed_bytes || 0)
  if (remain <= 0) return ''
  const sec = Math.ceil(remain / ep.speed)
  if (sec < 60) return `剩余 ${sec} 秒`
  if (sec < 3600) return `剩余 ${Math.floor(sec / 60)} 分 ${sec % 60} 秒`
  return `剩余 ${Math.floor(sec / 3600)} 小时 ${Math.floor((sec % 3600) / 60)} 分`
}

export function Downloads({ downloads, subs, onRefresh, onToast }: Props) {
  const [filter, setFilter] = useState<DownloadFilter>('all')
  const [showDirectModal, setShowDirectModal] = useState(false)
  const [directURI, setDirectURI] = useState('')
  const [directTorrentPath, setDirectTorrentPath] = useState('')
  const [directTitle, setDirectTitle] = useState('')
  const [directSubId, setDirectSubId] = useState<number>(0)
  const [submittingDirect, setSubmittingDirect] = useState(false)

  useEffect(() => {
    if (!showDirectModal) return
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') setShowDirectModal(false)
    }
    window.addEventListener('keydown', onKeyDown)
    return () => window.removeEventListener('keydown', onKeyDown)
  }, [showDirectModal])

  const act = async (ep: Episode, action: 'pause' | 'resume' | 'delete' | 'retry' | 'rearchive') => {
    try {
      await api.downloadAction(ep.id, ep.gid, action)
      if (action === 'retry') onToast('已重新提交下载')
      else if (action === 'rearchive') onToast('已重新执行归档')
      onRefresh()
    } catch (e: unknown) {
      onToast(e instanceof Error ? e.message : '操作失败')
    }
  }

  const bulk = async (action: 'pause_all' | 'resume_all' | 'clear_finished') => {
    try {
      await api.downloadBulk(action)
      if (action === 'clear_finished') onToast('已清理列表显示（去重记录与进度已保留）')
      onRefresh()
    } catch (e: unknown) {
      onToast(e instanceof Error ? e.message : '操作失败')
    }
  }

  const openPath = async (p: string) => {
    try {
      await api.openPath(p)
    } catch (e: unknown) {
      onToast(e instanceof Error ? e.message : '打开目录失败')
    }
  }

  const playFile = async (ep: Episode) => {
    try {
      await api.playFile(ep.dest_path, ep.sub_id, ep.episode_num)
    } catch (e: unknown) {
      onToast(e instanceof Error ? e.message : '启动播放器失败')
    }
  }

  const pickTorrentFile = async () => {
    try {
      const res = await api.pickFile('选择 BitTorrent 种子文件', '种子文件 (*.torrent)|*.torrent|所有文件 (*.*)|*.*')
      if (res.path) {
        setDirectTorrentPath(res.path)
        setDirectURI('')
      }
    } catch {
      // 用户取消
    }
  }

  const submitDirect = async () => {
    if (!directURI.trim() && !directTorrentPath.trim()) {
      onToast('请粘贴磁力链接或选择本地 .torrent 种子文件')
      return
    }
    setSubmittingDirect(true)
    try {
      await api.directDownload({
        sub_id: directSubId,
        title: directTitle.trim(),
        uri: directURI.trim(),
        torrent_path: directTorrentPath.trim(),
      })
      setShowDirectModal(false)
      setDirectURI('')
      setDirectTorrentPath('')
      setDirectTitle('')
      setDirectSubId(0)
      onToast('已加入下载队列')
      onRefresh()
    } catch (e: unknown) {
      onToast(e instanceof Error ? e.message : '提交下载失败')
    } finally {
      setSubmittingDirect(false)
    }
  }

  const activeList = downloads.filter((d) => d.status === 'downloading' || d.status === 'pending' || d.status === 'paused')
  const doneList = downloads.filter(
    (d) => d.status === 'archived' || d.status === 'completed' || d.status === 'failed' || d.status === 'archive_failed'
  )
  const list = filter === 'active' ? activeList : filter === 'done' ? doneList : downloads

  return (
    <div className="space-y-5 pb-8">
      <div className="flex flex-wrap items-center justify-between gap-3 pb-4 border-b border-white/[0.07]">
        <div>
          <h1 className="text-xl font-semibold text-white">下载</h1>
          <p className="text-xs text-zinc-400 mt-0.5">支持单集与合集多集自动归档，也可直接投喂磁力链或本地种子</p>
        </div>
        <div className="flex items-center gap-2 flex-wrap">
          <button
            onClick={() => setShowDirectModal(true)}
            className="flex items-center gap-1.5 px-3.5 py-1.5 rounded-lg btn-primary text-xs font-semibold cursor-pointer"
          >
            <Magnet className="w-3.5 h-3.5" />
            添加磁力 / 种子
          </button>
          {downloads.length > 0 && (
            <>
              <button
                onClick={() => bulk('resume_all')}
                className="flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-[#1A1C22] hover:bg-[#23262E] border border-white/[0.08] text-xs text-zinc-200 cursor-pointer"
              >
                <Play className="w-3.5 h-3.5" />
                全部继续
              </button>
              <button
                onClick={() => bulk('pause_all')}
                className="flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-[#1A1C22] hover:bg-[#23262E] border border-white/[0.08] text-xs text-zinc-200 cursor-pointer"
              >
                <Pause className="w-3.5 h-3.5" />
                全部暂停
              </button>
              <button
                onClick={() => bulk('clear_finished')}
                title="仅隐藏已完成任务，不影响去重和已下载集数统计"
                className="flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-[#1A1C22] hover:bg-[#23262E] border border-white/[0.08] text-xs text-zinc-400 hover:text-zinc-200 cursor-pointer"
              >
                <Eraser className="w-3.5 h-3.5" />
                清理已完成
              </button>
            </>
          )}
        </div>
      </div>

      {downloads.length > 0 && (
        <div className="flex items-center gap-1.5">
          {(
            [
              { id: 'all', label: `全部 (${downloads.length})` },
              { id: 'active', label: `进行中 (${activeList.length})` },
              { id: 'done', label: `已结束 (${doneList.length})` },
            ] as { id: DownloadFilter; label: string }[]
          ).map((t) => (
            <button
              key={t.id}
              onClick={() => setFilter(t.id)}
              className={`px-3 py-1.5 rounded-lg text-xs font-medium transition cursor-pointer ${
                filter === t.id
                  ? 'btn-primary font-semibold'
                  : 'bg-[#16181D] text-zinc-400 hover:text-zinc-100 hover:bg-white/[0.07] border border-white/[0.06]'
              }`}
            >
              {t.label}
            </button>
          ))}
        </div>
      )}

      {list.length === 0 ? (
        <div className="surface-card rounded-2xl p-12 text-center space-y-2">
          <DownloadCloud className="w-8 h-8 text-zinc-600 mx-auto" />
          <div className="text-sm font-medium text-zinc-300">当前没有下载任务</div>
          <div className="text-xs text-zinc-500">可在「订阅」页剧集工作台批量选集下载，或点右上角直投磁力 / 种子</div>
        </div>
      ) : (
        <div className="space-y-2.5">
          {list.map((ep) => {
            const badge = STATUS_MAP[ep.status] || { label: ep.status, cls: 'bg-white/[0.08] text-zinc-300' }
            const pct = Math.min(100, Math.max(0, ep.progress || 0))
            const eta = formatETA(ep)
            return (
              <div key={ep.id} className="surface-card rounded-xl p-4 space-y-2.5">
                <div className="flex items-start justify-between gap-3">
                  <div className="min-w-0 flex-1">
                    <div className="flex items-center gap-2 flex-wrap">
                      <span className="font-medium text-sm text-white">{ep.sub_title || '直投任务'}</span>
                      {ep.episode_num && (
                        <span className="px-1.5 py-0.5 rounded bg-white/[0.08] text-zinc-200 text-[11px] font-medium">
                          第 {ep.episode_num} 集
                        </span>
                      )}
                      {ep.version && ep.version >= 2 && (
                        <span className="px-1.5 py-0.5 rounded bg-amber-500/15 text-amber-300 text-[11px] font-medium">
                          v{ep.version}
                        </span>
                      )}
                      <span className={`px-1.5 py-0.5 rounded text-[11px] font-medium ${badge.cls}`}>{badge.label}</span>
                    </div>
                    <div className="text-xs text-zinc-400 break-all mt-1">{ep.title}</div>
                    {ep.error_msg && <div className="text-xs text-rose-400 mt-1">{ep.error_msg}</div>}
                  </div>

                  <div className="flex items-center gap-1.5 shrink-0">
                    {ep.status === 'downloading' && (
                      <button
                        onClick={() => act(ep, 'pause')}
                        className="p-2 rounded-lg bg-white/[0.07] hover:bg-white/[0.14] text-zinc-200 cursor-pointer"
                        title="暂停"
                      >
                        <Pause className="w-3.5 h-3.5" />
                      </button>
                    )}
                    {ep.status === 'paused' && (
                      <button
                        onClick={() => act(ep, 'resume')}
                        className="p-2 rounded-lg btn-primary cursor-pointer"
                        title="继续"
                      >
                        <Play className="w-3.5 h-3.5" />
                      </button>
                    )}
                    {ep.status === 'failed' && (
                      <button
                        onClick={() => act(ep, 'retry')}
                        className="flex items-center gap-1 px-3 py-1.5 rounded-lg bg-white/[0.08] hover:bg-white/[0.14] text-xs text-zinc-100 cursor-pointer"
                        title="重新提交下载"
                      >
                        <RotateCcw className="w-3.5 h-3.5" />
                        重试
                      </button>
                    )}
                    {ep.status === 'archive_failed' && (
                      <button
                        onClick={() => act(ep, 'rearchive')}
                        className="flex items-center gap-1 px-3 py-1.5 rounded-lg bg-amber-500/20 hover:bg-amber-500/30 text-xs text-amber-300 cursor-pointer"
                        title="重新尝试重命名归档"
                      >
                        <Archive className="w-3.5 h-3.5" />
                        重归档
                      </button>
                    )}
                    {ep.dest_path && (
                      <>
                        <button
                          onClick={() => playFile(ep)}
                          className="flex items-center gap-1 px-3 py-1.5 rounded-lg btn-primary text-xs font-semibold cursor-pointer"
                        >
                          <PlayCircle className="w-3.5 h-3.5" />
                          播放
                        </button>
                        <button
                          onClick={() => openPath(ep.dest_path)}
                          className="p-2 rounded-lg bg-white/[0.07] hover:bg-white/[0.14] text-zinc-200 cursor-pointer"
                          title="打开所在目录"
                        >
                          <FolderOpen className="w-3.5 h-3.5" />
                        </button>
                      </>
                    )}
                    <button
                      onClick={() => act(ep, 'delete')}
                      className="p-2 rounded-lg bg-white/[0.05] hover:bg-rose-500/20 text-zinc-400 hover:text-rose-300 cursor-pointer"
                      title="删除任务"
                    >
                      <Trash2 className="w-3.5 h-3.5" />
                    </button>
                  </div>
                </div>

                {/* Progress */}
                <div className="space-y-1.5">
                  <div className="h-1.5 rounded-full bg-white/[0.08] overflow-hidden">
                    <div
                      className={`h-full rounded-full transition-all duration-300 ${
                        ep.status === 'archived'
                          ? 'bg-emerald-400'
                          : ep.status === 'failed'
                          ? 'bg-rose-400'
                          : ep.status === 'archive_failed'
                          ? 'bg-amber-400'
                          : 'bg-zinc-100'
                      }`}
                      style={{ width: `${pct}%` }}
                    />
                  </div>
                  <div className="flex items-center justify-between text-[11px] text-zinc-400 flex-wrap gap-2">
                    <div className="flex items-center gap-3 tabular-nums">
                      <span className="font-mono text-zinc-200">{pct.toFixed(1)}%</span>
                      {ep.size_bytes > 0 && (
                        <span>
                          {ep.completed_bytes && ep.status === 'downloading'
                            ? `${formatBytes(ep.completed_bytes)} / ${formatBytes(ep.size_bytes)}`
                            : formatBytes(ep.size_bytes)}
                        </span>
                      )}
                      {ep.status === 'downloading' && (
                        <span className="text-zinc-500">
                          连接 {ep.connections ?? 0} · 做种 {ep.seeders ?? 0}
                        </span>
                      )}
                    </div>
                    <div className="flex items-center gap-3 tabular-nums">
                      {eta && <span className="text-zinc-400">{eta}</span>}
                      {ep.status === 'downloading' && (
                        <span className="text-sky-300 font-mono font-medium">{formatSpeed(ep.speed)}</span>
                      )}
                    </div>
                  </div>
                </div>
              </div>
            )
          })}
        </div>
      )}

      {/* Direct Magnet / Torrent Modal */}
      {showDirectModal && (
        <div
          onClick={() => setShowDirectModal(false)}
          className="fixed inset-0 z-50 flex items-center justify-center bg-black/70 backdrop-blur-sm p-5"
        >
          <div
            onClick={(e) => e.stopPropagation()}
            className="w-full max-w-lg rounded-2xl bg-[#14161A] border border-white/[0.1] p-5 space-y-4 shadow-2xl"
          >
            <div className="flex items-center justify-between">
              <h3 className="text-sm font-semibold text-white">添加磁力链接 / 种子文件</h3>
              <button
                onClick={() => setShowDirectModal(false)}
                className="p-1.5 rounded-lg bg-white/[0.05] hover:bg-white/[0.1] text-zinc-400 hover:text-white cursor-pointer"
              >
                <X className="w-4 h-4" />
              </button>
            </div>

            <div className="space-y-3">
              <div>
                <label className="text-xs text-zinc-400">磁力链接（magnet:?）或 .torrent 网址</label>
                <textarea
                  rows={3}
                  value={directURI}
                  onChange={(e) => {
                    setDirectURI(e.target.value)
                    if (e.target.value.trim()) setDirectTorrentPath('')
                  }}
                  placeholder="magnet:?xt=urn:btih:..."
                  className="mt-1 w-full field-input rounded-lg px-3 py-2 text-xs font-mono"
                />
              </div>

              <div className="flex items-center gap-2">
                <button
                  onClick={pickTorrentFile}
                  className="flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-white/[0.08] hover:bg-white/[0.14] text-xs text-zinc-200 cursor-pointer shrink-0"
                >
                  <FileUp className="w-3.5 h-3.5" />
                  选择本地 .torrent 文件
                </button>
                {directTorrentPath && (
                  <span className="text-xs text-emerald-300 font-mono truncate" title={directTorrentPath}>
                    {directTorrentPath}
                  </span>
                )}
              </div>

              <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                <div>
                  <label className="text-xs text-zinc-400">任务名称（可选）</label>
                  <input
                    value={directTitle}
                    onChange={(e) => setDirectTitle(e.target.value)}
                    placeholder="留空自动识别"
                    className="mt-1 w-full field-input rounded-lg px-3 py-2 text-xs"
                  />
                </div>
                <div>
                  <label className="text-xs text-zinc-400">关联到订阅（下完自动重命名归档）</label>
                  <select
                    value={directSubId}
                    onChange={(e) => setDirectSubId(Number(e.target.value))}
                    className="mt-1 w-full field-select rounded-lg px-3 py-2 text-xs"
                  >
                    <option value={0}>不关联（直接存到 Direct 目录）</option>
                    {subs.map((s) => (
                      <option key={s.id} value={s.id}>
                        {s.title_cn || s.title} (S{String(s.season).padStart(2, '0')})
                      </option>
                    ))}
                  </select>
                </div>
              </div>
            </div>

            <div className="flex justify-end gap-2 pt-1">
              <button
                onClick={() => setShowDirectModal(false)}
                className="px-3.5 py-1.5 rounded-lg text-xs text-zinc-400 hover:text-white cursor-pointer"
              >
                取消
              </button>
              <button
                disabled={submittingDirect}
                onClick={submitDirect}
                className="px-4 py-1.5 rounded-lg btn-primary text-xs font-semibold cursor-pointer disabled:opacity-50"
              >
                {submittingDirect ? '提交中...' : '开始下载'}
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  )
}
