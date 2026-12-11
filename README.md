# AniCatcher

一款轻量、稳定、零门槛的 **Windows 原生全自动追番桌面软件**（Go + WebView2 + SQLite WAL + React 19 + aria2-next）。

内置当季新番发现与全站跨季搜番、单番精细筛选、高速 BT 下载引擎、多集智能重命名归档、7 天追番周历、系统托盘常驻与桌面通知，开箱即用，支持标准安装版与绿色便携版。

## 核心特性

### 番剧发现与持久化追更
- **当季番表 + 全站跨季搜番**：对接蜜柑计划（Mikanani）按季度与放送日浏览新番，支持一键全站搜索任意年代老番；融合 Bangumi API 自动补全中文名、评分、简介与总集数，封面本地代理缓存防裂图。
- **单番精细编辑与专属规则**：支持修改中文归档名、季数（`Season`）、集数偏移（`EpisodeOffset`）、总集数、放送日、**原地切换字幕组**、单番独立自动下载开关（跟随全局 / 强制自动 / 强制手动）、起始追更集数、包含/排除关键词与实时命中测试。
- **追番补番工作台**：剧集列表实时联动本地状态（已归档 / 下载中 / 失败），支持关键词过滤、仅看符合偏好、多选一键批量补番、`v2/v3` 修订版高亮与替换、已归档直接播放并自动推进观看进度。
- **7 天追番周历**：概览页直观呈现周一至周日排期、今日高亮与已看/已下进度。

### 高速下载引擎与自动归档
- **内置满速 BT 引擎（aria2-next）**：支持 TCP + uTP、协议加密、UPnP/NAT-PMP、Peer 黑名单与 100+ 公共 Trackers 一键在线同步；代理自动分流（番表与 `.torrent` 走系统/自定义代理，BT 传输纯直连）；具备崩溃自愈与 `.torrent` 重试机制。
- **磁力链 / 种子直投**：支持在下载页直接粘贴磁力链接或选择本地 `.torrent` 文件，可选关联某部订阅自动归档，或自由下载至 `Direct` 目录；失败任务支持一键重试。
- **单集与合集多集归档**：支持媒体库标准（`番名/Season 01/番名 - S01E05.mkv`）与字幕组收藏规范（`番名/Season 01/番名 [05] [规格] [字幕组].mkv`），合集包逐集归档并精准匹配外挂字幕，支持一键撤销还原与本地已有剧集扫描入库。
- **媒体库联动 & 安全保护**：可选自动生成 Emby / Jellyfin 标准 `tvshow.nfo` 与 `poster.jpg` 封面、归档完成 Webhook 通知；内置自定义播放器支持（PotPlayer / mpv）与低磁盘空间自动暂停保护。

### 原生桌面体验
- 单文件 Go 后端内嵌前端静态资源，后台常驻内存仅约 20 MB，完整支持 Per-Monitor V2 高分屏缩放。
- 跟随 Windows 系统浅色 / 深色主题（含 Win11 原生标题栏实时联动）。
- 纯 Win32 系统托盘常驻（动态悬停网速、右键全部暂停/继续）、单实例互斥唤醒、Windows 内核 **Job Object** 绑定子进程（退出零残留）。
- 数据与程序隔离：安装版数据存放于 `%APPDATA%\AniCatcher\`（覆盖升级/卸载不丢记录）；绿色便携版在同目录放置 `portable.flag` 时存于 `./data/`。

## 快速使用

直接前往 [Releases](https://github.com/Yukisomu/AniCatcher/releases) 页面下载最新版本：

- **`AniCatcher-Setup-v1.1.0.exe`**：Windows 图形安装包，支持覆盖升级与系统标准卸载。
- **`AniCatcher-Portable-v1.1.0.zip`**：绿色免安装便携版，解压后直接运行 `AniCatcher.exe`（内置 `portable.flag`，零系统写入）。

## 从源码构建

### 环境要求
- Windows 10 / 11（含 Edge WebView2 Runtime）
- Go 1.24+
- Node.js 20+ & `pnpm`
- MinGW `windres`（用于嵌入高分屏 Manifest 与应用图标）
- 将 `aria2-next.exe`（或 `aria2c.exe`）放入 `bin/` 目录

### 一键构建
```powershell
pwsh -NoProfile -File .\build_installer.ps1
```
构建产物默认输出至 `dist_release/`，可通过 `-OutputDir` 参数指定输出目录。

### 运行单元测试
```powershell
go test -v ./internal/...
```

## License

[MIT](./LICENSE)
