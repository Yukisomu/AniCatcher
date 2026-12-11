import { FolderOpen, PlayCircle, RotateCcw, Archive } from 'lucide-react'
import { api, ArchiveRecord } from '../api'

interface Props {
  history: ArchiveRecord[]
  onRefresh: () => void
  onToast: (msg: string) => void
}

function formatTime(iso?: string): string {
  if (!iso) return ''
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return ''
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`
}

export function History({ history, onRefresh, onToast }: Props) {
  const revert = async (rec: ArchiveRecord) => {
    try {
      await api.revertHistory(rec.id)
      onToast('已还原到原路径')
      onRefresh()
    } catch (e: unknown) {
      onToast(e instanceof Error ? e.message : '还原失败')
    }
  }

  const openPath = async (p: string) => {
    try {
      await api.openPath(p)
    } catch (e: unknown) {
      onToast(e instanceof Error ? e.message : '打开目录失败')
    }
  }

  const playFile = async (rec: ArchiveRecord) => {
    try {
      await api.playFile(rec.archived_path, rec.sub_id, rec.episode_num)
      onRefresh()
    } catch (e: unknown) {
      onToast(e instanceof Error ? e.message : '启动播放器失败')
    }
  }

  return (
    <div className="space-y-5 pb-8">
      <div className="pb-4 border-b border-white/[0.07]">
        <h1 className="text-xl font-semibold text-white">归档</h1>
        <p className="text-xs text-zinc-400 mt-0.5">记录已归档的视频路径，支持还原到原位置</p>
      </div>

      {history.length === 0 ? (
        <div className="surface-card rounded-2xl p-12 text-center space-y-2">
          <Archive className="w-8 h-8 text-zinc-600 mx-auto" />
          <div className="text-sm font-medium text-zinc-300">暂无归档记录</div>
          <div className="text-xs text-zinc-500">下载完成的视频会自动归档并显示在此处</div>
        </div>
      ) : (
        <div className="space-y-2.5">
          {history.map((rec) => (
            <div key={rec.id} className="surface-card rounded-xl p-4 flex items-center justify-between gap-4">
              <div className="min-w-0 flex-1 space-y-1">
                <div className="flex items-center gap-2 flex-wrap">
                  <span className="font-medium text-sm text-white">{rec.anime_title}</span>
                  {rec.episode_num && (
                    <span className="px-1.5 py-0.5 rounded bg-white/[0.08] text-zinc-200 text-[11px]">
                      第 {rec.episode_num} 集
                    </span>
                  )}
                  {rec.reverted && (
                    <span className="px-1.5 py-0.5 rounded bg-amber-500/15 text-amber-300 text-[11px]">已还原</span>
                  )}
                  {rec.created_at && (
                    <span className="text-[11px] text-zinc-500 tabular-nums ml-auto">{formatTime(rec.created_at)}</span>
                  )}
                </div>
                <div className="text-xs text-emerald-300 font-mono truncate" title={rec.archived_path}>
                  {rec.archived_path}
                </div>
                <div className="text-[11px] text-zinc-500 font-mono truncate" title={rec.original_path}>
                  原路径：{rec.original_path}
                </div>
              </div>

              <div className="flex items-center gap-1.5 shrink-0">
                {!rec.reverted && (
                  <>
                    <button
                      onClick={() => playFile(rec)}
                      className="flex items-center gap-1 px-3 py-1.5 rounded-lg btn-primary text-xs font-semibold transition cursor-pointer"
                    >
                      <PlayCircle className="w-3.5 h-3.5" />
                      播放
                    </button>
                    <button
                      onClick={() => openPath(rec.archived_path)}
                      className="p-2 rounded-lg bg-white/[0.07] hover:bg-white/[0.14] text-zinc-200 cursor-pointer"
                      title="在资源管理器中显示"
                    >
                      <FolderOpen className="w-3.5 h-3.5" />
                    </button>
                    <button
                      onClick={() => revert(rec)}
                      className="p-2 rounded-lg bg-white/[0.05] hover:bg-amber-500/20 text-zinc-400 hover:text-amber-300 cursor-pointer"
                      title="还原文件"
                    >
                      <RotateCcw className="w-3.5 h-3.5" />
                    </button>
                  </>
                )}
              </div>
            </div>
          ))}
        </div>
      )}
    </div>
  )
}
