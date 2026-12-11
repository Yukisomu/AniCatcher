import { useEffect, useRef, useState } from 'react'
import { FolderOpen, Save, Download, Upload, ShieldCheck, RefreshCw, Monitor, Sun, Moon, Play, Webhook } from 'lucide-react'
import { api, BackupPayload, Settings as SettingsType } from '../api'

interface Props {
  settings: SettingsType
  onSaved: (s: SettingsType) => void
  onToast: (msg: string) => void
}

type SettingsTab = 'general' | 'engine' | 'backup'

const BOOL_TOGGLES: { key: keyof SettingsType; label: string }[] = [
  { key: 'auto_download', label: '发现新剧集时自动下载（可在单番编辑页独立覆盖）' },
  { key: 'auto_replace_v2', label: '允许修订版（v2 / v3）自动替换已下载旧版本' },
  { key: 'exclude_batch', label: '跳过合集包（Batch / BDRip）' },
  { key: 'exclude_specials', label: '跳过预告与特典（PV / SP / OVA）' },
  { key: 'notify_on_complete', label: '归档完成后发送系统通知' },
  { key: 'minimize_to_tray', label: '关闭窗口时最小化到系统托盘' },
  { key: 'auto_start', label: '开机自动启动（最小化到托盘）' },
]

export function Settings({ settings, onSaved, onToast }: Props) {
  const [section, setSection] = useState<SettingsTab>('general')
  const [cfg, setCfg] = useState<SettingsType>({ ...settings })
  const [saving, setSaving] = useState(false)
  const [restarting, setRestarting] = useState(false)
  const [syncingTrackers, setSyncingTrackers] = useState(false)
  const [testingWebhook, setTestingWebhook] = useState(false)
  const [sysProxy, setSysProxy] = useState('')
  const fileInputRef = useRef<HTMLInputElement>(null)

  useEffect(() => {
    setCfg({ ...settings })
    api
      .detectProxy()
      .then((r) => setSysProxy(r.system_proxy || ''))
      .catch(() => {})
  }, [settings])

  const pickDir = async () => {
    try {
      const res = await api.pickFolder()
      if (res.path) setCfg((prev) => ({ ...prev, download_dir: res.path }))
    } catch {
      // 用户取消选择
    }
  }

  const pickPlayer = async () => {
    try {
      const res = await api.pickFile('选择视频播放器程序（如 PotPlayer / mpv）', '可执行文件 (*.exe)|*.exe|所有文件 (*.*)|*.*')
      if (res.path) setCfg((prev) => ({ ...prev, custom_player_path: res.path }))
    } catch {
      // 用户取消选择
    }
  }

  const save = async (override?: SettingsType) => {
    const target = override || cfg
    setSaving(true)
    try {
      const saved = await api.saveSettings(target)
      onSaved(saved)
      onToast('设置已保存')
    } catch (e: unknown) {
      onToast(e instanceof Error ? e.message : '保存失败')
    } finally {
      setSaving(false)
    }
  }

  const switchTheme = async (theme: SettingsType['theme']) => {
    const next = { ...cfg, theme }
    setCfg(next)
    await save(next)
  }

  const saveAndRestartEngine = async () => {
    setRestarting(true)
    try {
      const saved = await api.saveSettings(cfg)
      onSaved(saved)
      await api.restartEngine()
      onToast('引擎参数已生效')
    } catch (e: unknown) {
      onToast(e instanceof Error ? e.message : '重启引擎失败')
    } finally {
      setRestarting(false)
    }
  }

  const syncTrackers = async () => {
    setSyncingTrackers(true)
    try {
      const res = await api.syncTrackers()
      setCfg((prev) => ({ ...prev, custom_trackers: res.trackers }))
      onToast(`已获取 ${res.count} 条公共 Trackers，点击「应用并重启引擎」生效`)
    } catch (e: unknown) {
      onToast(e instanceof Error ? e.message : '同步 Trackers 失败')
    } finally {
      setSyncingTrackers(false)
    }
  }

  const testWebhook = async () => {
    if (!cfg.webhook_url?.trim()) {
      onToast('请先填写 Webhook 地址')
      return
    }
    setTestingWebhook(true)
    try {
      await api.testWebhook(cfg.webhook_url.trim())
      onToast('Webhook 测试推送成功')
    } catch (e: unknown) {
      onToast(e instanceof Error ? e.message : 'Webhook 推送失败')
    } finally {
      setTestingWebhook(false)
    }
  }

  const exportBackup = async () => {
    try {
      const data = await api.exportBackup()
      const blob = new Blob([JSON.stringify(data, null, 2)], { type: 'application/json' })
      const url = URL.createObjectURL(blob)
      const a = document.createElement('a')
      a.href = url
      a.download = `AniCatcher-Backup-${new Date().toISOString().slice(0, 10)}.json`
      a.click()
      URL.revokeObjectURL(url)
      onToast('备份已导出')
    } catch (e: unknown) {
      onToast(e instanceof Error ? e.message : '导出备份失败')
    }
  }

  const importBackup = async (file: File) => {
    try {
      const text = await file.text()
      const payload = JSON.parse(text) as BackupPayload
      const res = await api.importBackup(payload)
      onToast(`已恢复 ${res.imported} 条订阅记录`)
    } catch (e: unknown) {
      onToast(e instanceof Error ? e.message : '导入失败，请确认备份文件格式')
    }
  }

  const clampNum = (raw: string, fallback: number, min: number, max?: number) => {
    const n = Number(raw)
    if (!Number.isFinite(n)) return fallback
    const low = Math.max(min, n)
    return max !== undefined ? Math.min(max, low) : low
  }

  return (
    <div className="space-y-5 pb-12 max-w-4xl mx-auto">
      {/* Header */}
      <div className="flex flex-wrap items-center justify-between gap-3 pb-4 border-b border-white/[0.07]">
        <div>
          <h1 className="text-xl font-semibold text-white">设置</h1>
          <p className="text-xs text-zinc-400 mt-0.5">管理下载目录、筛选规则、播放器与引擎参数</p>
        </div>
        <div className="flex items-center gap-2">
          {section === 'engine' && (
            <button
              disabled={restarting}
              onClick={saveAndRestartEngine}
              className="flex items-center gap-1.5 px-3.5 py-2 rounded-lg bg-[#1A1C22] hover:bg-[#22252D] border border-white/[0.08] text-xs font-medium text-zinc-200 cursor-pointer disabled:opacity-50"
            >
              <RefreshCw className={`w-3.5 h-3.5 ${restarting ? 'animate-spin' : ''}`} />
              {restarting ? '重启中...' : '应用并重启引擎'}
            </button>
          )}
          <button
            disabled={saving}
            onClick={() => save()}
            className="flex items-center gap-1.5 px-4 py-2 rounded-lg btn-primary text-xs font-semibold transition cursor-pointer disabled:opacity-50"
          >
            <Save className="w-3.5 h-3.5" />
            {saving ? '保存中...' : '保存'}
          </button>
        </div>
      </div>

      {/* Section tabs */}
      <div className="flex items-center gap-1.5">
        {(
          [
            { id: 'general', label: '常规' },
            { id: 'engine', label: '下载引擎' },
            { id: 'backup', label: '数据备份' },
          ] as { id: SettingsTab; label: string }[]
        ).map((t) => (
          <button
            key={t.id}
            onClick={() => setSection(t.id)}
            className={`px-3.5 py-1.5 rounded-lg text-xs font-medium transition cursor-pointer ${
              section === t.id
                ? 'btn-primary font-semibold'
                : 'bg-[#16181D] text-zinc-400 hover:text-zinc-100 hover:bg-white/[0.07] border border-white/[0.06]'
            }`}
          >
            {t.label}
          </button>
        ))}
      </div>

      {section === 'general' && (
        <div className="space-y-4">
          {/* Theme */}
          <div className="surface-card rounded-xl p-5 space-y-3">
            <h2 className="text-sm font-semibold text-white">外观</h2>
            <div className="grid grid-cols-3 gap-3">
              {(
                [
                  { id: 'system', label: '跟随系统', desc: '实时匹配 Windows 主题', icon: Monitor },
                  { id: 'light', label: '浅色', desc: '浅色界面', icon: Sun },
                  { id: 'dark', label: '深色', desc: '深色界面', icon: Moon },
                ] as { id: SettingsType['theme']; label: string; desc: string; icon: typeof Monitor }[]
              ).map((t) => {
                const Icon = t.icon
                const active = (cfg.theme || 'system') === t.id
                return (
                  <button
                    key={t.id}
                    onClick={() => switchTheme(t.id)}
                    className={`text-left p-3.5 rounded-xl border transition cursor-pointer flex items-start gap-3 ${
                      active
                        ? 'border-white/40 bg-white/[0.08]'
                        : 'border-white/[0.08] bg-white/[0.02] hover:bg-white/[0.05]'
                    }`}
                  >
                    <Icon className="w-4 h-4 mt-0.5 shrink-0 text-zinc-300" />
                    <div>
                      <div className="text-xs font-semibold text-white">{t.label}</div>
                      <div className="text-[11px] text-zinc-400 mt-0.5">{t.desc}</div>
                    </div>
                  </button>
                )
              })}
            </div>
          </div>

          {/* Save Dir & Naming & Player */}
          <div className="surface-card rounded-xl p-5 space-y-4">
            <h2 className="text-sm font-semibold text-white">保存目录、归档命名与播放器</h2>
            <div className="space-y-2">
              <label className="text-[11px] text-zinc-400">番剧归档根目录</label>
              <div className="flex items-center gap-2.5">
                <input
                  value={cfg.download_dir}
                  onChange={(e) => setCfg({ ...cfg, download_dir: e.target.value })}
                  className="flex-1 field-input rounded-lg px-3.5 py-2 text-xs font-mono"
                />
                <button
                  onClick={pickDir}
                  className="flex items-center gap-1.5 px-3.5 py-2 rounded-lg bg-white/[0.08] hover:bg-white/[0.14] text-xs font-medium text-zinc-100 cursor-pointer shrink-0"
                >
                  <FolderOpen className="w-3.5 h-3.5" />
                  更改目录
                </button>
              </div>
            </div>

            <div className="space-y-2">
              <label className="text-[11px] text-zinc-400">自定义本地播放器（留空使用系统默认播放器，支持 PotPlayer / mpv）</label>
              <div className="flex items-center gap-2.5">
                <input
                  value={cfg.custom_player_path || ''}
                  onChange={(e) => setCfg({ ...cfg, custom_player_path: e.target.value })}
                  placeholder="例如 C:\Program Files\DAUM\PotPlayer\PotPlayerMini64.exe"
                  className="flex-1 field-input rounded-lg px-3.5 py-2 text-xs font-mono"
                />
                <button
                  onClick={pickPlayer}
                  className="flex items-center gap-1.5 px-3.5 py-2 rounded-lg bg-white/[0.08] hover:bg-white/[0.14] text-xs font-medium text-zinc-100 cursor-pointer shrink-0"
                >
                  <Play className="w-3.5 h-3.5" />
                  选择程序
                </button>
              </div>
            </div>

            <div className="grid grid-cols-2 gap-3 pt-1">
              {(
                [
                  {
                    id: 'media',
                    title: '媒体库规范（默认）',
                    sample: '番名/Season 01/番名 - S01E05.mkv',
                    desc: '适用于 Emby / Jellyfin / Plex 刮削',
                  },
                  {
                    id: 'fansub',
                    title: '字幕组规范',
                    sample: '番名/Season 01/番名 [05] [1080P] [字幕组].mkv',
                    desc: '保留字幕组与画质规格',
                  },
                ] as { id: SettingsType['naming_mode']; title: string; sample: string; desc: string }[]
              ).map((m) => (
                <button
                  key={m.id}
                  onClick={() => setCfg({ ...cfg, naming_mode: m.id })}
                  className={`text-left p-3.5 rounded-xl border transition cursor-pointer ${
                    cfg.naming_mode === m.id
                      ? 'border-white/40 bg-white/[0.08]'
                      : 'border-white/[0.08] bg-white/[0.02] hover:bg-white/[0.05]'
                  }`}
                >
                  <div className="text-xs font-semibold text-white">{m.title}</div>
                  <div className="text-[11px] font-mono text-zinc-300 mt-1">{m.sample}</div>
                  <div className="text-[11px] text-zinc-400 mt-1">{m.desc}</div>
                </button>
              ))}
            </div>
          </div>

          {/* Filter & Desktop behavior */}
          <div className="surface-card rounded-xl p-5 space-y-4">
            <h2 className="text-sm font-semibold text-white">筛选规则与行为</h2>
            <div className="grid grid-cols-2 gap-4">
              <div>
                <label className="text-xs text-zinc-400">字幕语言</label>
                <select
                  value={cfg.preferred_lang}
                  onChange={(e) => setCfg({ ...cfg, preferred_lang: e.target.value as SettingsType['preferred_lang'] })}
                  className="mt-1.5 w-full field-select rounded-lg px-3 py-2 text-xs"
                >
                  <option value="chs_jp">简日双语</option>
                  <option value="chs">简体中文</option>
                  <option value="cht_jp">繁日双语</option>
                  <option value="any">不限</option>
                </select>
              </div>
              <div>
                <label className="text-xs text-zinc-400">分辨率</label>
                <select
                  value={cfg.preferred_res}
                  onChange={(e) => setCfg({ ...cfg, preferred_res: e.target.value as SettingsType['preferred_res'] })}
                  className="mt-1.5 w-full field-select rounded-lg px-3 py-2 text-xs"
                >
                  <option value="1080p">1080P</option>
                  <option value="4k">4K</option>
                  <option value="720p">跳过 4K</option>
                  <option value="any">不限</option>
                </select>
              </div>
            </div>

            <div className="divide-y divide-white/[0.05] pt-1">
              {BOOL_TOGGLES.map((item) => (
                <label key={item.key} className="flex items-center justify-between py-2.5 cursor-pointer">
                  <span className="text-xs text-zinc-200">{item.label}</span>
                  <input
                    type="checkbox"
                    checked={Boolean(cfg[item.key])}
                    onChange={(e) => setCfg({ ...cfg, [item.key]: e.target.checked })}
                    className="accent-zinc-300 w-4 h-4"
                  />
                </label>
              ))}
            </div>
          </div>

          {/* Media Server / NFO / Webhook */}
          <div className="surface-card rounded-xl p-5 space-y-3.5">
            <div className="flex items-center gap-2">
              <Webhook className="w-4 h-4 text-zinc-300" />
              <h2 className="text-sm font-semibold text-white">媒体库联动（Emby / Jellyfin / Plex）</h2>
            </div>
            <label className="flex items-center justify-between py-1 cursor-pointer">
              <span className="text-xs text-zinc-200">归档时自动在番剧根目录写入 tvshow.nfo 与 poster.jpg 封面</span>
              <input
                type="checkbox"
                checked={Boolean(cfg.write_nfo)}
                onChange={(e) => setCfg({ ...cfg, write_nfo: e.target.checked })}
                className="accent-zinc-300 w-4 h-4"
              />
            </label>
            <div className="space-y-1.5">
              <label className="text-[11px] text-zinc-400">归档完成 Webhook 通知 URL（留空不启用）</label>
              <div className="flex items-center gap-2">
                <input
                  value={cfg.webhook_url || ''}
                  onChange={(e) => setCfg({ ...cfg, webhook_url: e.target.value })}
                  placeholder="http://127.0.0.1:8096/Library/Refresh?api_key=..."
                  className="flex-1 field-input rounded-lg px-3.5 py-2 text-xs font-mono"
                />
                <button
                  disabled={testingWebhook}
                  onClick={testWebhook}
                  className="px-3.5 py-2 rounded-lg bg-white/[0.08] hover:bg-white/[0.14] text-xs font-medium text-zinc-100 cursor-pointer shrink-0 disabled:opacity-50"
                >
                  {testingWebhook ? '推送中...' : '测试连通'}
                </button>
              </div>
            </div>
          </div>
        </div>
      )}

      {section === 'engine' && (
        <div className="surface-card rounded-xl p-5 space-y-5">
          <div className="flex items-center justify-between flex-wrap gap-2 pb-3 border-b border-white/[0.07]">
            <div>
              <h2 className="text-sm font-semibold text-white">下载引擎（aria2-next）</h2>
              <p className="text-[11px] text-zinc-400 mt-0.5">
                系统代理：{sysProxy || '未检测到（直连）'} · 修改底层 BT 参数后需重启引擎生效
              </p>
            </div>
          </div>

          {/* Network & RSS */}
          <div className="space-y-3">
            <div className="text-xs font-semibold text-zinc-300">网络与接口</div>
            <div className="grid grid-cols-1 md:grid-cols-3 gap-3.5">
              <div>
                <label className="text-[11px] text-zinc-400">番表 / 种子代理（BT 始终直连）</label>
                <select
                  value={cfg.proxy_mode}
                  onChange={(e) => setCfg({ ...cfg, proxy_mode: e.target.value as SettingsType['proxy_mode'] })}
                  className="mt-1 w-full field-select rounded-lg px-3 py-2 text-xs"
                >
                  <option value="auto">跟随系统代理</option>
                  <option value="custom">自定义代理</option>
                  <option value="none">直连</option>
                </select>
              </div>
              <div>
                <label className="text-[11px] text-zinc-400">自定义代理地址</label>
                <input
                  value={cfg.custom_proxy}
                  onChange={(e) => setCfg({ ...cfg, custom_proxy: e.target.value })}
                  placeholder="http://127.0.0.1:7897"
                  className="mt-1 w-full field-input rounded-lg px-3 py-2 text-xs font-mono"
                />
              </div>
              <div>
                <label className="text-[11px] text-zinc-400">Mikan 镜像地址</label>
                <input
                  value={cfg.mikan_mirror}
                  onChange={(e) => setCfg({ ...cfg, mikan_mirror: e.target.value })}
                  placeholder="https://mikanani.me"
                  className="mt-1 w-full field-input rounded-lg px-3 py-2 text-xs font-mono"
                />
              </div>
            </div>
          </div>

          {/* BT Protocol */}
          <div className="space-y-3 pt-3 border-t border-white/[0.07]">
            <div className="text-xs font-semibold text-zinc-300">BT 传输与连接池</div>
            <div className="grid grid-cols-1 md:grid-cols-3 gap-3.5">
              <div>
                <label className="text-[11px] text-zinc-400">监听端口 (listen-port)</label>
                <input
                  type="number"
                  min={1024}
                  max={65535}
                  value={cfg.bt_listen_port}
                  onChange={(e) => setCfg({ ...cfg, bt_listen_port: clampNum(e.target.value, 29125, 1024, 65535) })}
                  className="mt-1 w-full field-input rounded-lg px-3 py-2 text-xs font-mono"
                />
              </div>
              <div>
                <label className="text-[11px] text-zinc-400">最大总连接数 (bt-max-connections)</label>
                <input
                  type="number"
                  min={50}
                  max={2000}
                  value={cfg.bt_max_connections}
                  onChange={(e) => setCfg({ ...cfg, bt_max_connections: clampNum(e.target.value, 500, 50, 2000) })}
                  className="mt-1 w-full field-input rounded-lg px-3 py-2 text-xs font-mono"
                />
              </div>
              <div>
                <label className="text-[11px] text-zinc-400">单任务最大 Peer (bt-max-peers)</label>
                <input
                  type="number"
                  min={20}
                  max={500}
                  value={cfg.bt_max_peers}
                  onChange={(e) => setCfg({ ...cfg, bt_max_peers: clampNum(e.target.value, 128, 20, 500) })}
                  className="mt-1 w-full field-input rounded-lg px-3 py-2 text-xs font-mono"
                />
              </div>
              <div>
                <label className="text-[11px] text-zinc-400">传输协议 (bt-transport)</label>
                <select
                  value={cfg.bt_transport}
                  onChange={(e) => setCfg({ ...cfg, bt_transport: e.target.value as SettingsType['bt_transport'] })}
                  className="mt-1 w-full field-select rounded-lg px-3 py-2 text-xs"
                >
                  <option value="both">TCP + uTP</option>
                  <option value="tcp">仅 TCP</option>
                  <option value="utp">仅 uTP</option>
                </select>
              </div>
              <div>
                <label className="text-[11px] text-zinc-400">协议加密 (bt-encryption)</label>
                <select
                  value={cfg.bt_encryption}
                  onChange={(e) => setCfg({ ...cfg, bt_encryption: e.target.value as SettingsType['bt_encryption'] })}
                  className="mt-1 w-full field-select rounded-lg px-3 py-2 text-xs"
                >
                  <option value="preferred">优先加密</option>
                  <option value="required">强制加密</option>
                  <option value="disabled">关闭</option>
                </select>
              </div>
              <div>
                <label className="text-[11px] text-zinc-400">磁盘分配 (file-allocation)</label>
                <select
                  value={cfg.file_allocation}
                  onChange={(e) =>
                    setCfg({ ...cfg, file_allocation: e.target.value as SettingsType['file_allocation'] })
                  }
                  className="mt-1 w-full field-select rounded-lg px-3 py-2 text-xs"
                >
                  <option value="trunc">trunc</option>
                  <option value="none">none</option>
                  <option value="prealloc">prealloc</option>
                </select>
              </div>
              <div>
                <label className="text-[11px] text-zinc-400">Peer ID 前缀</label>
                <input
                  value={cfg.bt_peer_id_prefix}
                  onChange={(e) => setCfg({ ...cfg, bt_peer_id_prefix: e.target.value })}
                  className="mt-1 w-full field-input rounded-lg px-3 py-2 text-xs font-mono"
                />
              </div>
              <div>
                <label className="text-[11px] text-zinc-400">客户端标识 (bt-user-agent)</label>
                <input
                  value={cfg.bt_user_agent}
                  onChange={(e) => setCfg({ ...cfg, bt_user_agent: e.target.value })}
                  className="mt-1 w-full field-input rounded-lg px-3 py-2 text-xs font-mono"
                />
              </div>
              <div className="flex items-end pb-2">
                <label className="flex items-center gap-2 text-xs text-zinc-200 cursor-pointer">
                  <input
                    type="checkbox"
                    checked={cfg.bt_port_mapping}
                    onChange={(e) => setCfg({ ...cfg, bt_port_mapping: e.target.checked })}
                    className="accent-zinc-300 w-4 h-4"
                  />
                  启用 UPnP / NAT-PMP
                </label>
              </div>
            </div>
          </div>

          {/* Limits & Transfer */}
          <div className="space-y-3 pt-3 border-t border-white/[0.07]">
            <div className="text-xs font-semibold text-zinc-300">并发、限速、空间保护与归档</div>
            <div className="grid grid-cols-1 md:grid-cols-3 gap-3.5">
              <div>
                <label className="text-[11px] text-zinc-400">最大并发下载数</label>
                <input
                  type="number"
                  min={1}
                  max={12}
                  value={cfg.max_concurrent}
                  onChange={(e) => setCfg({ ...cfg, max_concurrent: clampNum(e.target.value, 3, 1, 12) })}
                  className="mt-1 w-full field-input rounded-lg px-3 py-2 text-xs font-mono"
                />
              </div>
              <div>
                <label className="text-[11px] text-zinc-400">下载限速 KB/s（0 不限）</label>
                <input
                  type="number"
                  min={0}
                  value={cfg.speed_limit_kb}
                  onChange={(e) => setCfg({ ...cfg, speed_limit_kb: clampNum(e.target.value, 0, 0) })}
                  className="mt-1 w-full field-input rounded-lg px-3 py-2 text-xs font-mono"
                />
              </div>
              <div>
                <label className="text-[11px] text-zinc-400">上传限速 KB/s（0 不限）</label>
                <input
                  type="number"
                  min={0}
                  value={cfg.upload_limit_kb}
                  onChange={(e) => setCfg({ ...cfg, upload_limit_kb: clampNum(e.target.value, 0, 0) })}
                  className="mt-1 w-full field-input rounded-lg px-3 py-2 text-xs font-mono"
                />
              </div>
              <div>
                <label className="text-[11px] text-zinc-400">做种时长（分钟，0 下完即停）</label>
                <input
                  type="number"
                  min={0}
                  value={cfg.seed_minutes}
                  onChange={(e) => setCfg({ ...cfg, seed_minutes: clampNum(e.target.value, 0, 0) })}
                  className="mt-1 w-full field-input rounded-lg px-3 py-2 text-xs font-mono"
                />
              </div>
              <div>
                <label className="text-[11px] text-zinc-400">轮询间隔（分钟）</label>
                <input
                  type="number"
                  min={5}
                  max={180}
                  value={cfg.poll_interval_min}
                  onChange={(e) => setCfg({ ...cfg, poll_interval_min: clampNum(e.target.value, 15, 5, 180) })}
                  className="mt-1 w-full field-input rounded-lg px-3 py-2 text-xs font-mono"
                />
              </div>
              <div>
                <label className="text-[11px] text-zinc-400">文件归档方式</label>
                <select
                  value={cfg.transfer_mode}
                  onChange={(e) => setCfg({ ...cfg, transfer_mode: e.target.value as SettingsType['transfer_mode'] })}
                  className="mt-1 w-full field-select rounded-lg px-3 py-2 text-xs"
                >
                  <option value="move">移动（开启做种时自动改用硬链接防断种）</option>
                  <option value="hardlink">硬链接（同盘不占空间）</option>
                  <option value="copy">复制</option>
                </select>
              </div>
              <div>
                <label className="text-[11px] text-zinc-400">低磁盘空间保护阈值 GB（0 关闭）</label>
                <input
                  type="number"
                  min={0}
                  max={500}
                  value={cfg.low_disk_warn_gb ?? 5}
                  onChange={(e) => setCfg({ ...cfg, low_disk_warn_gb: clampNum(e.target.value, 5, 0, 500) })}
                  className="mt-1 w-full field-input rounded-lg px-3 py-2 text-xs font-mono"
                />
              </div>
            </div>
          </div>

          {/* Trackers */}
          <div className="space-y-2 pt-3 border-t border-white/[0.07]">
            <div className="flex items-center justify-between gap-2">
              <label className="text-xs font-semibold text-zinc-300">附加 Trackers（每行一条）</label>
              <button
                disabled={syncingTrackers}
                onClick={syncTrackers}
                className="flex items-center gap-1.5 px-3 py-1 rounded-lg bg-white/[0.08] hover:bg-white/[0.14] text-xs text-zinc-200 cursor-pointer disabled:opacity-50"
              >
                <RefreshCw className={`w-3 h-3 ${syncingTrackers ? 'animate-spin' : ''}`} />
                {syncingTrackers ? '同步中...' : '同步公共 Trackers'}
              </button>
            </div>
            <textarea
              rows={4}
              value={cfg.custom_trackers}
              onChange={(e) => setCfg({ ...cfg, custom_trackers: e.target.value })}
              placeholder="udp://tracker.opentrackr.org:1337/announce"
              className="w-full field-input rounded-lg p-3 text-xs font-mono"
            />
          </div>
        </div>
      )}

      {section === 'backup' && (
        <div className="surface-card rounded-xl p-5 space-y-4">
          <div className="flex items-start gap-3">
            <ShieldCheck className="w-4 h-4 text-emerald-400 mt-0.5 shrink-0" />
            <div>
              <h2 className="text-sm font-semibold text-white">配置与订阅备份</h2>
              <p className="text-xs text-zinc-400 mt-1">
                数据与程序分离存放，支持导出或导入 JSON 备份，覆盖升级不会清除已有记录。
              </p>
            </div>
          </div>
          <div className="flex items-center gap-2.5 pt-1">
            <button
              onClick={exportBackup}
              className="flex items-center gap-1.5 px-4 py-2 rounded-lg btn-primary text-xs font-semibold cursor-pointer"
            >
              <Download className="w-3.5 h-3.5" />
              导出备份
            </button>
            <button
              onClick={() => fileInputRef.current?.click()}
              className="flex items-center gap-1.5 px-4 py-2 rounded-lg bg-white/[0.08] hover:bg-white/[0.14] text-xs font-medium text-zinc-100 cursor-pointer"
            >
              <Upload className="w-3.5 h-3.5" />
              导入备份
            </button>
            <input
              ref={fileInputRef}
              type="file"
              accept=".json"
              className="hidden"
              onChange={(e) => {
                const f = e.target.files?.[0]
                if (f) importBackup(f)
                e.target.value = ''
              }}
            />
          </div>
        </div>
      )}
    </div>
  )
}
