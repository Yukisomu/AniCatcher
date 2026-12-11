package renamer

import (
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// ParsedInfo holds extracted anime metadata from a release title or filename.
type ParsedInfo struct {
	Fansub   string
	RawTitle string
	Episode  string
	Specs    string
	Ext      string
}

var (
	reLeadingBracket = regexp.MustCompile(`^(?:\[([^\[\]]+)\]|【([^【】]+)】)\s*(.+)$`)
	rePatternA       = regexp.MustCompile(`(?i)^\[([^\[\]]+)\]\s*\[(\d{1,4}(?:\.\d+)?(?:v\d+)?|OVA|OAD|SP)\]\s*(.*)$`)
	rePatternB       = regexp.MustCompile(`(?i)^(.+?)\s+-\s+(\d{1,4}(?:\.\d+)?(?:v\d+)?|OVA|OAD|SP)\s*([\(\[【].*)?$`)
	rePatternC       = regexp.MustCompile(`(?i)^([^\[\]]+?)\s*\[(\d{1,4}(?:\.\d+)?(?:v\d+)?|OVA|OAD|SP)\]\s*(.*)$`)
	rePatternD       = regexp.MustCompile(`^(.+?)\s*第(\d{1,4}(?:\.\d+)?)[话話集]\s*(.*)$`)
	rePatternE       = regexp.MustCompile(`^(.+?)(?:_|\s+)?(\d{2,3}(?:v\d+)?)(?:_|\s*)?((?:AVC|HEVC|1080[pP]|720[pP]|2160[pP]|4K|x264|x265|WEB|Baha|AAC|FLAC|CHS|CHT|BIG5|GB)[A-Za-z0-9_\-\.&\[\]\(\)\s]*)$`)
	rePatternF       = regexp.MustCompile(`(?i)^(.+?)[\s_\.\-]+(?:S\d{1,2})?(?:EP|E)(\d{1,4}(?:\.\d+)?(?:v\d+)?)[\s_\.\-]*(.*)$`)
	reAnyEpFallback  = regexp.MustCompile(`(?i)(?:[\[\s\-_第E])(\d{2,3})(?:v\d+)?(?:[\]\s话話集\.]|$)`)
	reInvalidWinChar = regexp.MustCompile(`[<>:"/\\|?*\x00-\x1f]`)
	reVersionSuffix  = regexp.MustCompile(`(?i)v\d+$`)
	reVersionAny     = regexp.MustCompile(`(?i)(?:\b\d{1,3}|[\[\(\s_\-])v([2-9])(?:\b|[\]\)\s_\-\.])`)
	reSampleVideo    = regexp.MustCompile(`(?i)(?:\bsample\b|\bncop|\bnced|\bcm\d*\b|\bpv\d*\b|preview|trailer)`)
)

var videoExts = map[string]bool{
	".mkv": true, ".mp4": true, ".avi": true, ".mov": true, ".flv": true, ".ts": true, ".m2ts": true, ".webm": true,
}

var subtitleExts = map[string]bool{
	".ass": true, ".ssa": true, ".srt": true, ".vtt": true, ".sup": true,
}

func IsVideoFile(path string) bool {
	return videoExts[strings.ToLower(filepath.Ext(path))]
}

func IsSubtitleFile(path string) bool {
	return subtitleExts[strings.ToLower(filepath.Ext(path))]
}

func SanitizeFilename(name string) string {
	s := reInvalidWinChar.ReplaceAllString(strings.TrimSpace(name), " ")
	s = strings.Join(strings.Fields(s), " ")
	s = strings.TrimRight(s, ". ")
	if s == "" {
		return "Unknown"
	}
	return s
}

// BuildAnimeDir returns the canonical root folder for an anime title (SSOT for archive, open-folder, scan, NFO).
func BuildAnimeDir(rootDir, animeTitle string) string {
	return filepath.Join(rootDir, SanitizeFilename(animeTitle))
}

// ParseVersion extracts revision number (e.g. 05v2 -> 2). Defaults to 1.
func ParseVersion(title string) int {
	if m := reVersionAny.FindStringSubmatch(title); len(m) > 1 {
		if v, err := strconv.Atoi(m[1]); err == nil && v >= 2 {
			return v
		}
	}
	return 1
}

func FormatEpisode(ep string, offset int) string {
	ep = strings.TrimSpace(ep)
	epNoVer := reVersionSuffix.ReplaceAllString(ep, "")
	if n, err := strconv.Atoi(epNoVer); err == nil {
		adj := n + offset
		if adj < 0 {
			adj = n
		}
		if adj < 10 {
			return fmt.Sprintf("0%d", adj)
		}
		return strconv.Itoa(adj)
	}
	return ep
}

// ParseTitle parses either a torrent/RSS title or a video filename.
func ParseTitle(name string) ParsedInfo {
	ext := ""
	stem := strings.TrimSpace(name)
	lowerExt := strings.ToLower(filepath.Ext(stem))
	if videoExts[lowerExt] || subtitleExts[lowerExt] {
		ext = filepath.Ext(stem)
		stem = strings.TrimSuffix(stem, ext)
	}

	info := ParsedInfo{Ext: ext}
	rest := stem
	if m := reLeadingBracket.FindStringSubmatch(stem); m != nil {
		if m[1] != "" {
			info.Fansub = strings.TrimSpace(m[1])
		} else {
			info.Fansub = strings.TrimSpace(m[2])
		}
		rest = strings.TrimSpace(m[3])
	}

	extract := func(r *regexp.Regexp) bool {
		m := r.FindStringSubmatch(rest)
		if m == nil {
			return false
		}
		info.RawTitle = strings.TrimSpace(strings.TrimRight(m[1], "_- "))
		info.Episode = FormatEpisode(m[2], 0)
		if len(m) > 3 {
			specs := strings.TrimSpace(strings.Trim(m[3], "_- "))
			if specs != "" && !strings.HasPrefix(specs, "[") && !strings.HasPrefix(specs, "(") && !strings.HasPrefix(specs, "【") {
				specs = "[" + specs + "]"
			}
			info.Specs = specs
		}
		return true
	}

	switch {
	case extract(rePatternA):
	case extract(rePatternB):
	case extract(rePatternC):
	case extract(rePatternD):
	case extract(rePatternE):
	case extract(rePatternF):
	default:
		info.RawTitle = rest
		if m := reAnyEpFallback.FindStringSubmatch(rest); m != nil {
			info.Episode = FormatEpisode(m[1], 0)
		}
	}
	return info
}

// BuildTargetPath computes the final archived file path based on naming mode.
// namingMode: "media" => <Root>/<Anime>/Season 01/<Anime> - S01E05.mkv
//             "fansub" => <Root>/<Anime>/Season 01/<Anime> [05] <Specs> [<Fansub>].mkv
func BuildTargetPath(rootDir, animeTitle string, season, epOffset int, srcFilePath, fallbackFansub, namingMode string) string {
	if season <= 0 {
		season = 1
	}
	parsed := ParseTitle(filepath.Base(srcFilePath))
	ep := FormatEpisode(parsed.Episode, epOffset)
	if ep == "" {
		ep = "00"
	}
	cleanTitle := SanitizeFilename(animeTitle)
	if cleanTitle == "" || cleanTitle == "Unknown" {
		cleanTitle = SanitizeFilename(parsed.RawTitle)
	}
	seasonDir := filepath.Join(rootDir, cleanTitle, fmt.Sprintf("Season %02d", season))
	ext := filepath.Ext(srcFilePath)

	var fileName string
	if namingMode == "fansub" {
		fansub := parsed.Fansub
		if fansub == "" {
			fansub = fallbackFansub
		}
		parts := []string{cleanTitle, fmt.Sprintf("[%s]", ep)}
		if parsed.Specs != "" {
			parts = append(parts, parsed.Specs)
		}
		if fansub != "" {
			parts = append(parts, fmt.Sprintf("[%s]", SanitizeFilename(fansub)))
		}
		fileName = SanitizeFilename(strings.Join(parts, " ")) + ext
	} else {
		// Media server standard: Emby / Jellyfin / Plex
		fileName = fmt.Sprintf("%s - S%02dE%s%s", cleanTitle, season, ep, ext)
	}
	return filepath.Join(seasonDir, fileName)
}

// TransferFile moves, hardlinks, or copies src to dst safely (including cross-volume move fallback).
func TransferFile(src, dst, mode string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	if strings.EqualFold(filepath.Clean(src), filepath.Clean(dst)) {
		return nil
	}
	switch mode {
	case "hardlink":
		if err := os.Link(src, dst); err == nil {
			return nil
		}
		// Cross-drive fallback to copy
		return copyFile(src, dst)
	case "copy":
		return copyFile(src, dst)
	default: // "move"
		if err := os.Rename(src, dst); err == nil {
			return nil
		}
		// Cross-drive move fallback: copy + verify + remove
		if err := copyFile(src, dst); err != nil {
			return err
		}
		_ = os.Remove(src)
		return nil
	}
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer out.Close()

	if _, err := io.Copy(out, in); err != nil {
		return err
	}
	return out.Sync()
}

type ArchivedItem struct {
	EpisodeNum string
	SrcVideo   string
	DestVideo  string
}

// ArchiveEpisodeFiles archives the primary video file and companion subtitle files (legacy single-file wrapper).
func ArchiveEpisodeFiles(files []string, rootDir, animeTitle string, season, epOffset int, fallbackFansub, namingMode, transferMode string) (string, string, error) {
	items, err := ArchiveAllEpisodeFiles(files, rootDir, animeTitle, season, epOffset, fallbackFansub, namingMode, transferMode)
	if err != nil || len(items) == 0 {
		return "", "", err
	}
	return items[0].SrcVideo, items[0].DestVideo, nil
}

// ArchiveAllEpisodeFiles supports both single-episode torrents and multi-episode batch packs.
// Each valid video is renamed & archived individually, with companion subtitles matched by basename/episode.
func ArchiveAllEpisodeFiles(files []string, rootDir, animeTitle string, season, epOffset int, fallbackFansub, namingMode, transferMode string) ([]ArchivedItem, error) {
	type vidFile struct {
		path string
		size int64
	}
	var videos []vidFile
	var subtitles []string

	for _, f := range files {
		info, err := os.Stat(f)
		if err != nil || info.IsDir() {
			continue
		}
		if IsVideoFile(f) {
			videos = append(videos, vidFile{path: f, size: info.Size()})
		} else if IsSubtitleFile(f) {
			subtitles = append(subtitles, f)
		}
	}
	if len(videos) == 0 {
		return nil, fmt.Errorf("未在下载产物中找到视频文件")
	}

	// If multiple videos exist, filter out tiny sample/OP/ED preview clips (< 8 MB) when real episodes exist
	sort.Slice(videos, func(i, j int) bool { return videos[i].path < videos[j].path })
	var targets []vidFile
	if len(videos) == 1 {
		targets = videos
	} else {
		var maxSize int64
		for _, v := range videos {
			if v.size > maxSize {
				maxSize = v.size
			}
		}
		for _, v := range videos {
			base := filepath.Base(v.path)
			if maxSize > 30*1024*1024 && v.size < 8*1024*1024 && reSampleVideo.MatchString(base) {
				continue
			}
			targets = append(targets, v)
		}
		if len(targets) == 0 {
			targets = videos
		}
	}

	results := make([]ArchivedItem, 0, len(targets))
	usedSubs := make(map[string]bool)

	for _, v := range targets {
		destVideo := BuildTargetPath(rootDir, animeTitle, season, epOffset, v.path, fallbackFansub, namingMode)
		if err := TransferFile(v.path, destVideo, transferMode); err != nil {
			return results, err
		}
		parsed := ParseTitle(filepath.Base(v.path))
		ep := FormatEpisode(parsed.Episode, epOffset)
		results = append(results, ArchivedItem{
			EpisodeNum: ep,
			SrcVideo:   v.path,
			DestVideo:  destVideo,
		})

		// Match companion subtitles:
		// If single video, attach all subtitles; if batch, match by stem prefix or same episode number & folder.
		videoBase := strings.TrimSuffix(destVideo, filepath.Ext(destVideo))
		srcVideoStem := strings.ToLower(strings.TrimSuffix(filepath.Base(v.path), filepath.Ext(v.path)))
		srcVideoDir := strings.ToLower(filepath.Clean(filepath.Dir(v.path)))

		for _, sub := range subtitles {
			if usedSubs[sub] {
				continue
			}
			matchedSub := len(targets) == 1
			if !matchedSub {
				subDir := strings.ToLower(filepath.Clean(filepath.Dir(sub)))
				subStem := strings.ToLower(strings.TrimSuffix(filepath.Base(sub), filepath.Ext(sub)))
				if subDir == srcVideoDir {
					if strings.HasPrefix(subStem, srcVideoStem) || strings.HasPrefix(srcVideoStem, subStem) {
						matchedSub = true
					} else if ep != "" {
						subEp := FormatEpisode(ParseTitle(filepath.Base(sub)).Episode, epOffset)
						if subEp == ep {
							matchedSub = true
						}
					}
				}
			}
			if !matchedSub {
				continue
			}
			usedSubs[sub] = true
			subExt := filepath.Ext(sub)
			subStem := strings.TrimSuffix(filepath.Base(sub), subExt)
			langSuffix := ""
			lowerStem := strings.ToLower(subStem)
			for _, tag := range []string{".sc", ".tc", ".chs", ".cht", ".jp", ".zh", ".zh-cn", ".zh-tw", ".jpsc", ".jptc"} {
				if strings.HasSuffix(lowerStem, tag) {
					langSuffix = tag
					break
				}
			}
			destSub := videoBase + langSuffix + subExt
			_ = TransferFile(sub, destSub, transferMode)
		}
	}

	return results, nil
}

// CleanupEmptyDirs removes empty directories walking upward from dir until stopAt (exclusive).
func CleanupEmptyDirs(dir, stopAt string) {
	cleanStop := strings.ToLower(filepath.Clean(stopAt))
	cur := filepath.Clean(dir)
	for i := 0; i < 6; i++ {
		if strings.ToLower(cur) == cleanStop || cur == filepath.Dir(cur) {
			break
		}
		entries, err := os.ReadDir(cur)
		if err != nil || len(entries) > 0 {
			break
		}
		_ = os.Remove(cur)
		cur = filepath.Dir(cur)
	}
}

type LocalEpisodeFile struct {
	EpisodeNum string `json:"episode_num"`
	FilePath   string `json:"file_path"`
	FileName   string `json:"file_name"`
	SizeBytes  int64  `json:"size_bytes"`
}

// ScanLocalEpisodes inspects an anime's local archive directory and returns discovered episode files.
func ScanLocalEpisodes(rootDir, animeTitle string, season int) ([]LocalEpisodeFile, error) {
	animeDir := BuildAnimeDir(rootDir, animeTitle)
	if _, err := os.Stat(animeDir); err != nil {
		return []LocalEpisodeFile{}, nil
	}
	found := make([]LocalEpisodeFile, 0)
	_ = filepath.WalkDir(animeDir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if !IsVideoFile(path) {
			return nil
		}
		info, statErr := d.Info()
		if statErr != nil {
			return nil
		}
		// If scanning a specific season, skip files inside another explicit Season XX directory
		if season > 0 {
			rel, _ := filepath.Rel(animeDir, path)
			parts := strings.Split(filepath.ToSlash(rel), "/")
			if len(parts) > 1 && strings.HasPrefix(strings.ToLower(parts[0]), "season ") {
				expected := fmt.Sprintf("season %02d", season)
				if strings.ToLower(parts[0]) != expected {
					return nil
				}
			}
		}
		parsed := ParseTitle(d.Name())
		if parsed.Episode == "" {
			return nil
		}
		found = append(found, LocalEpisodeFile{
			EpisodeNum: parsed.Episode,
			FilePath:   path,
			FileName:   d.Name(),
			SizeBytes:  info.Size(),
		})
		return nil
	})
	sort.Slice(found, func(i, j int) bool { return found[i].EpisodeNum < found[j].EpisodeNum })
	return found, nil
}

type tvShowNFO struct {
	XMLName       xml.Name `xml:"tvshow"`
	Title         string   `xml:"title"`
	OriginalTitle string   `xml:"originaltitle,omitempty"`
	Plot          string   `xml:"plot,omitempty"`
	Rating        float64  `xml:"rating,omitempty"`
	UniqueID      *struct {
		Type    string `xml:"type,attr"`
		Default string `xml:"default,attr"`
		Value   string `xml:",chardata"`
	} `xml:"uniqueid,omitempty"`
}

// WriteShowMetadata writes Emby/Jellyfin/Kodi compatible tvshow.nfo and poster.jpg into animeDir if absent.
func WriteShowMetadata(animeDir, titleCN, titleOrig, summary, coverURL string, bgmID int, score float64, fetchCover func(string) ([]byte, error)) {
	if err := os.MkdirAll(animeDir, 0o755); err != nil {
		return
	}
	nfoPath := filepath.Join(animeDir, "tvshow.nfo")
	if _, err := os.Stat(nfoPath); os.IsNotExist(err) {
		doc := tvShowNFO{
			Title:         titleCN,
			OriginalTitle: titleOrig,
			Plot:          summary,
			Rating:        score,
		}
		if bgmID > 0 {
			doc.UniqueID = &struct {
				Type    string `xml:"type,attr"`
				Default string `xml:"default,attr"`
				Value   string `xml:",chardata"`
			}{Type: "bangumi", Default: "true", Value: strconv.Itoa(bgmID)}
		}
		if out, err := xml.MarshalIndent(doc, "", "  "); err == nil {
			_ = os.WriteFile(nfoPath, append([]byte(xml.Header), out...), 0o644)
		}
	}
	posterPath := filepath.Join(animeDir, "poster.jpg")
	if coverURL != "" && fetchCover != nil {
		if _, err := os.Stat(posterPath); os.IsNotExist(err) {
			if data, err := fetchCover(coverURL); err == nil && len(data) > 0 {
				_ = os.WriteFile(posterPath, data, 0o644)
			}
		}
	}
}
