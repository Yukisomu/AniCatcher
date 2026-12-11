import { useState } from 'react'
import { FolderOpen, Check, ArrowRight } from 'lucide-react'
import { api, Settings } from '../api'

interface Props {
  settings: Settings
  onComplete: (updated: Settings) => void
}

export function OnboardingModal({ settings, onComplete }: Props) {
  const [step, setStep] = useState(1)
  const [cfg, setCfg] = useState<Settings>({ ...settings })
  const [saving, setSaving] = useState(false)
  const [err, setErr] = useState('')

  const pickDir = async () => {
    try {
      const res = await api.pickFolder()
      if (res.path) setCfg((prev) => ({ ...prev, download_dir: res.path }))
    } catch {
      // 用户取消选择
    }
  }

  const nextStep = () => {
    if (!cfg.download_dir.trim()) {
      setErr('请填写保存目录')
      return
    }
    setErr('')
    setStep(2)
  }

  const finish = async () => {
    setSaving(true)
    setErr('')
    try {
      const next = { ...cfg, download_dir: cfg.download_dir.trim(), onboarded: true }
      const saved = await api.saveSettings(next)
      onComplete(saved)
    } catch (e: unknown) {
      setErr(e instanceof Error ? e.message : '保存失败')
    } finally {
      setSaving(false)
    }
  }

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/70 p-6">
      <div className="w-full max-w-xl rounded-2xl overflow-hidden border border-white/[0.09] bg-[#14161A] shadow-2xl">
        {/* Header */}
        <div className="px-6 pt-5 pb-4 border-b border-white/[0.07] flex items-center justify-between">
          <div className="flex items-center gap-3">
            <img src="/logo.png" alt="Logo" className="w-9 h-9 rounded-xl ring-1 ring-white/10" />
            <div>
              <h2 className="text-base font-semibold tracking-tight text-white">初始化设置</h2>
              <p className="text-xs text-zinc-400 mt-0.5">设置保存目录与默认筛选条件</p>
            </div>
          </div>
          <div className="flex items-center gap-1.5">
            {[1, 2].map((n) => (
              <span
                key={n}
                className={`h-1.5 rounded-full transition-all ${
                  step === n ? 'w-6 bg-zinc-100' : 'w-1.5 bg-white/20'
                }`}
              />
            ))}
          </div>
        </div>

        <div className="p-6">
          {step === 1 ? (
            <div className="space-y-5">
              <div>
                <div className="text-xs font-medium text-zinc-400 mb-1">步骤 1 / 2</div>
                <h3 className="text-base font-semibold text-white">番剧保存目录与命名方式</h3>
                <p className="text-xs text-zinc-400 mt-1">下载完成后将按番名和季度自动归档。</p>
              </div>

              <div className="flex items-center gap-2.5">
                <input
                  value={cfg.download_dir}
                  onChange={(e) => setCfg({ ...cfg, download_dir: e.target.value })}
                  className="flex-1 field-input rounded-lg px-3.5 py-2.5 text-sm font-mono"
                  placeholder="例如 D:\Downloads\Ani"
                />
                <button
                  onClick={pickDir}
                  className="flex items-center gap-1.5 px-3.5 py-2.5 rounded-lg bg-white/[0.08] hover:bg-white/[0.14] text-xs font-medium text-zinc-100 transition cursor-pointer shrink-0"
                >
                  <FolderOpen className="w-4 h-4" />
                  选择目录
                </button>
              </div>

              <div className="grid grid-cols-2 gap-3">
                <button
                  onClick={() => setCfg({ ...cfg, naming_mode: 'media' })}
                  className={`text-left p-3.5 rounded-xl border transition cursor-pointer ${
                    cfg.naming_mode === 'media'
                      ? 'border-white/40 bg-white/[0.08]'
                      : 'border-white/[0.08] bg-white/[0.02] hover:bg-white/[0.05]'
                  }`}
                >
                  <div className="flex items-center justify-between">
                    <span className="font-medium text-white text-xs">媒体库规范（默认）</span>
                    {cfg.naming_mode === 'media' && <Check className="w-3.5 h-3.5 text-zinc-200" />}
                  </div>
                  <p className="text-[11px] text-zinc-300 mt-1.5 font-mono">番名/Season 01/番名 - S01E05.mkv</p>
                  <p className="text-[11px] text-zinc-400 mt-1">适用于 Emby / Jellyfin / Plex 刮削</p>
                </button>

                <button
                  onClick={() => setCfg({ ...cfg, naming_mode: 'fansub' })}
                  className={`text-left p-3.5 rounded-xl border transition cursor-pointer ${
                    cfg.naming_mode === 'fansub'
                      ? 'border-white/40 bg-white/[0.08]'
                      : 'border-white/[0.08] bg-white/[0.02] hover:bg-white/[0.05]'
                  }`}
                >
                  <div className="flex items-center justify-between">
                    <span className="font-medium text-white text-xs">字幕组规范</span>
                    {cfg.naming_mode === 'fansub' && <Check className="w-3.5 h-3.5 text-zinc-200" />}
                  </div>
                  <p className="text-[11px] text-zinc-300 mt-1.5 font-mono">番名 [05] [1080P] [字幕组].mkv</p>
                  <p className="text-[11px] text-zinc-400 mt-1">保留画质规格与字幕组署名</p>
                </button>
              </div>

              {err && <div className="text-xs text-rose-400">{err}</div>}

              <div className="flex justify-end pt-2">
                <button
                  onClick={nextStep}
                  className="flex items-center gap-1.5 px-5 py-2 rounded-lg btn-primary font-semibold text-xs transition cursor-pointer"
                >
                  下一步
                  <ArrowRight className="w-3.5 h-3.5" />
                </button>
              </div>
            </div>
          ) : (
            <div className="space-y-5">
              <div>
                <div className="text-xs font-medium text-zinc-400 mb-1">步骤 2 / 2</div>
                <h3 className="text-base font-semibold text-white">默认筛选偏好</h3>
                <p className="text-xs text-zinc-400 mt-1">用于自动追番时的默认筛选条件，后续可在设置中修改。</p>
              </div>

              <div>
                <div className="text-xs text-zinc-400 mb-2">字幕语言</div>
                <div className="grid grid-cols-4 gap-2.5">
                  {[
                    { id: 'chs_jp', label: '简日双语', sub: '默认' },
                    { id: 'chs', label: '简体中文', sub: '仅简体' },
                    { id: 'cht_jp', label: '繁日双语', sub: '繁体与日文' },
                    { id: 'any', label: '不限', sub: '匹配全部' },
                  ].map((opt) => (
                    <button
                      key={opt.id}
                      onClick={() => setCfg({ ...cfg, preferred_lang: opt.id as Settings['preferred_lang'] })}
                      className={`p-3 rounded-xl border text-left transition cursor-pointer ${
                        cfg.preferred_lang === opt.id
                          ? 'border-white/40 bg-white/[0.08]'
                          : 'border-white/[0.08] bg-white/[0.02] hover:bg-white/[0.05]'
                      }`}
                    >
                      <div className="text-xs font-medium text-white">{opt.label}</div>
                      <div className="text-[11px] text-zinc-400 mt-0.5">{opt.sub}</div>
                    </button>
                  ))}
                </div>
              </div>

              <div>
                <div className="text-xs text-zinc-400 mb-2">分辨率</div>
                <div className="grid grid-cols-3 gap-2.5">
                  {[
                    { id: '1080p', label: '1080P', sub: '常规推荐' },
                    { id: '4k', label: '4K', sub: '高码率' },
                    { id: 'any', label: '不限', sub: '不限制' },
                  ].map((opt) => (
                    <button
                      key={opt.id}
                      onClick={() => setCfg({ ...cfg, preferred_res: opt.id as Settings['preferred_res'] })}
                      className={`p-3 rounded-xl border text-left transition cursor-pointer ${
                        cfg.preferred_res === opt.id
                          ? 'border-white/40 bg-white/[0.08]'
                          : 'border-white/[0.08] bg-white/[0.02] hover:bg-white/[0.05]'
                      }`}
                    >
                      <div className="text-xs font-medium text-white">{opt.label}</div>
                      <div className="text-[11px] text-zinc-400 mt-0.5">{opt.sub}</div>
                    </button>
                  ))}
                </div>
              </div>

              {err && <div className="text-xs text-rose-400">{err}</div>}

              <div className="flex items-center justify-between pt-2">
                <button
                  onClick={() => setStep(1)}
                  className="px-3.5 py-2 rounded-lg text-xs text-zinc-400 hover:text-white transition cursor-pointer"
                >
                  上一步
                </button>
                <button
                  disabled={saving}
                  onClick={finish}
                  className="px-5 py-2 rounded-lg btn-primary font-semibold text-xs transition cursor-pointer disabled:opacity-50"
                >
                  {saving ? '保存中...' : '完成'}
                </button>
              </div>
            </div>
          )}
        </div>
      </div>
    </div>
  )
}
