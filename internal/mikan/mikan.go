package mikan

import (
	"encoding/xml"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"anicatcher/internal/db"
	"anicatcher/internal/renamer"
	"anicatcher/internal/winutil"
)

type SeasonOption struct {
	Year      int    `json:"year"`
	SeasonStr string `json:"season_str"` // 冬 | 春 | 夏 | 秋
	Label     string `json:"label"`      // e.g. "2026 秋季新番"
	Key       string `json:"key"`        // e.g. "2026-秋"
}

type SeasonAnime struct {
	MikanID  string `json:"mikan_id"`
	Title    string `json:"title"`
	CoverURL string `json:"cover_url"`
	Weekday  int    `json:"weekday"` // 1=Mon..6=Sat, 0=Sun, 7=Movie, 8=OVA
}

type SubgroupInfo struct {
	SubgroupID   string   `json:"subgroup_id"`
	SubgroupName string   `json:"subgroup_name"`
	RSSURL       string   `json:"rss_url"`
	LatestTitle  string   `json:"latest_title"`
	LatestEp     string   `json:"latest_ep"`
	SampleTags   []string `json:"sample_tags"`
	ReleaseCount int      `json:"release_count"`
	UpdatedAt    string   `json:"updated_at"`
}

type BangumiDetail struct {
	MikanID   string         `json:"mikan_id"`
	Title     string         `json:"title"`
	CoverURL  string         `json:"cover_url"`
	BgmID     int            `json:"bgm_id"`
	Subgroups []SubgroupInfo `json:"subgroups"`
}

type RSSItem struct {
	Title       string   `json:"title"`
	Link        string   `json:"link"`
	TorrentURL  string   `json:"torrent_url"`
	TorrentHash string   `json:"torrent_hash"`
	SizeBytes   int64    `json:"size_bytes"`
	PubDate     string   `json:"pub_date"`
	EpisodeNum  string   `json:"episode_num"`
	Version     int      `json:"version"`
	Fansub      string   `json:"fansub"`
	Tags        []string `json:"tags"`
	Matched     bool     `json:"matched"`
	Reason      string   `json:"reason"`
}

func CurrentSeason() SeasonOption {
	now := time.Now()
	y := now.Year()
	m := now.Month()
	var s string
	switch {
	case m >= 1 && m <= 3:
		s = "冬"
	case m >= 4 && m <= 6:
		s = "春"
	case m >= 7 && m <= 9:
		s = "夏"
	default:
		s = "秋"
	}
	return SeasonOption{
		Year:      y,
		SeasonStr: s,
		Label:     fmt.Sprintf("%d %s季新番", y, s),
		Key:       fmt.Sprintf("%d-%s", y, s),
	}
}

func RecentSeasons(count int) []SeasonOption {
	if count <= 0 {
		count = 8
	}
	order := []string{"冬", "春", "夏", "秋"}
	cur := CurrentSeason()
	idx := 0
	for i, s := range order {
		if s == cur.SeasonStr {
			idx = i
			break
		}
	}
	y := cur.Year
	res := make([]SeasonOption, 0, count)
	for i := 0; i < count; i++ {
		s := order[idx]
		res = append(res, SeasonOption{
			Year:      y,
			SeasonStr: s,
			Label:     fmt.Sprintf("%d %s季新番", y, s),
			Key:       fmt.Sprintf("%d-%s", y, s),
		})
		idx--
		if idx < 0 {
			idx = 3
			y--
		}
	}
	return res
}

type Client struct {
	Mirror      string
	ProxyMode   string
	CustomProxy string
	client      *http.Client
}

func NewClient(cfg db.Settings) *Client {
	mirror := strings.TrimRight(strings.TrimSpace(cfg.MikanMirror), "/")
	if mirror == "" {
		mirror = "https://mikanani.me"
	}
	return &Client{
		Mirror:      mirror,
		ProxyMode:   cfg.ProxyMode,
		CustomProxy: cfg.CustomProxy,
		client:      winutil.NewHTTPClient(cfg.ProxyMode, cfg.CustomProxy, 25*time.Second),
	}
}

func (c *Client) httpClient() *http.Client {
	if c.client != nil {
		return c.client
	}
	return winutil.NewHTTPClient(c.ProxyMode, c.CustomProxy, 25*time.Second)
}

func (c *Client) getBytes(rawURL string) ([]byte, error) {
	req, err := http.NewRequest("GET", rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/130.0.0.0 Safari/537.36")
	req.Header.Set("Accept-Language", "zh-CN,zh;q=0.9,en;q=0.8")
	resp, err := c.httpClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("HTTP %d from %s", resp.StatusCode, rawURL)
	}
	return io.ReadAll(resp.Body)
}

func (c *Client) absURL(u string) string {
	u = strings.TrimSpace(u)
	if u == "" {
		return ""
	}
	if strings.HasPrefix(u, "http://") || strings.HasPrefix(u, "https://") {
		return u
	}
	if strings.HasPrefix(u, "//") {
		return "https:" + u
	}
	if !strings.HasPrefix(u, "/") {
		u = "/" + u
	}
	return c.Mirror + u
}

var (
	reDayHeader   = regexp.MustCompile(`(?is)data-dayofweek="(\d+)"`)
	reLiBlock     = regexp.MustCompile(`(?is)<li[^>]*>(.*?)</li>`)
	reBangumiID   = regexp.MustCompile(`data-bangumiid="(\d+)"`)
	reBangumiHref = regexp.MustCompile(`href="/Home/Bangumi/(\d+)"`)
	reCoverSrc    = regexp.MustCompile(`data-src="([^"]+)"`)
	reAnTitle     = regexp.MustCompile(`(?is)class="an-text"[^>]*title="([^"]+)"`)
	reAnTitleAlt  = regexp.MustCompile(`(?is)<a[^>]*href="/Home/Bangumi/(\d+)"[^>]*>([^<]+)</a>`)
	reBgmLink     = regexp.MustCompile(`bgm\.tv/subject/(\d+)`)
	reTitleTag    = regexp.MustCompile(`(?is)<p class="bangumi-title"[^>]*>([^<]+)`)
	rePoster      = regexp.MustCompile(`background-image:\s*url\('([^']+)'\)`)
	reSubHeader   = regexp.MustCompile(`(?is)<div class="subgroup-text" id="(\d+)">(.*?)</div>`)
	reSubName     = regexp.MustCompile(`(?is)<a[^>]*class="[^"]*subgroup-name[^"]*"[^>]*>([^<]+)</a>`)
	reSubNameAlt  = regexp.MustCompile(`(?is)<a[^>]*href="/Home/PublishGroup/\d+"[^>]*>([^<]+)</a>`)
	reSubRSS      = regexp.MustCompile(`href="(/RSS/Bangumi\?[^"]+)"`)
	reMagnetTitle = regexp.MustCompile(`(?is)<a[^>]*class="magnet-link-wrap"[^>]*>([^<]+)</a>`)
	reHash40      = regexp.MustCompile(`(?i)([0-9a-f]{40})`)
	reRevTag      = regexp.MustCompile(`(?i)\b\d{1,3}(v[2-9])\b`)
	reLangCHS     = regexp.MustCompile(`(?i)(?:简|(?:\b|[\[\(\s_\-&/])(?:chs|gb|sc|zh-cn)(?:\b|[\]\)\s_\-&/]))`)
	reLangCHT     = regexp.MustCompile(`(?i)(?:繁|(?:\b|[\[\(\s_\-&/])(?:cht|big5|tc|zh-tw)(?:\b|[\]\)\s_\-&/]))`)
	reLangJP      = regexp.MustCompile(`(?i)(?:日|双语|雙語|(?:\b|[\[\(\s_\-&/])(?:jp|jpn|jpsc|jptc)(?:\b|[\]\)\s_\-&/]))`)
)

// FetchSeason scrapes Mikanani's seasonal cover flow by day of week.
func (c *Client) FetchSeason(year int, seasonStr string) ([]SeasonAnime, error) {
	u := fmt.Sprintf("%s/Home/BangumiCoverFlowByDayOfWeek?year=%d&seasonStr=%s", c.Mirror, year, url.QueryEscape(seasonStr))
	bodyBytes, err := c.getBytes(u)
	if err != nil {
		return nil, fmt.Errorf("拉取蜜柑季度番表失败: %w", err)
	}
	page := string(bodyBytes)

	// Split by data-dayofweek markers robustly
	locs := reDayHeader.FindAllStringSubmatchIndex(page, -1)
	if len(locs) == 0 {
		return nil, fmt.Errorf("未解析到当季番表内容，请检查网络或代理设置")
	}

	seen := make(map[string]bool)
	result := make([]SeasonAnime, 0, 64)

	for i, loc := range locs {
		dayStr := page[loc[2]:loc[3]]
		day, _ := strconv.Atoi(dayStr)
		start := loc[0]
		end := len(page)
		if i+1 < len(locs) {
			end = locs[i+1][0]
		}
		chunk := page[start:end]

		lis := reLiBlock.FindAllStringSubmatch(chunk, -1)
		for _, li := range lis {
			inner := li[1]
			idM := reBangumiID.FindStringSubmatch(inner)
			if idM == nil {
				continue
			}
			mid := idM[1]
			if seen[mid] {
				continue
			}
			seen[mid] = true

			title := ""
			if tm := reAnTitle.FindStringSubmatch(inner); tm != nil {
				title = html.UnescapeString(strings.TrimSpace(tm[1]))
			} else if tm := reAnTitleAlt.FindStringSubmatch(inner); tm != nil {
				title = html.UnescapeString(strings.TrimSpace(tm[2]))
			}
			if title == "" {
				continue
			}
			cover := ""
			if cm := reCoverSrc.FindStringSubmatch(inner); cm != nil {
				cover = c.absURL(cm[1])
			}
			result = append(result, SeasonAnime{
				MikanID:  mid,
				Title:    title,
				CoverURL: cover,
				Weekday:  day,
			})
		}
	}
	return result, nil
}

// SearchAnime searches Mikanani across all seasons/years by anime keyword.
func (c *Client) SearchAnime(keyword string) ([]SeasonAnime, error) {
	kw := strings.TrimSpace(keyword)
	if kw == "" {
		return []SeasonAnime{}, nil
	}
	u := fmt.Sprintf("%s/Home/Search?searchstr=%s", c.Mirror, url.QueryEscape(kw))
	bodyBytes, err := c.getBytes(u)
	if err != nil {
		return nil, fmt.Errorf("搜索蜜柑番剧失败: %w", err)
	}
	page := string(bodyBytes)

	seen := make(map[string]bool)
	result := make([]SeasonAnime, 0, 24)
	lis := reLiBlock.FindAllStringSubmatch(page, -1)
	for _, li := range lis {
		inner := li[1]
		var mid string
		if idM := reBangumiID.FindStringSubmatch(inner); idM != nil {
			mid = idM[1]
		} else if hrefM := reBangumiHref.FindStringSubmatch(inner); hrefM != nil {
			mid = hrefM[1]
		}
		if mid == "" || seen[mid] {
			continue
		}
		seen[mid] = true

		title := ""
		if tm := reAnTitle.FindStringSubmatch(inner); tm != nil {
			title = html.UnescapeString(strings.TrimSpace(tm[1]))
		} else if tm := reAnTitleAlt.FindStringSubmatch(inner); tm != nil {
			title = html.UnescapeString(strings.TrimSpace(tm[2]))
		}
		if title == "" {
			continue
		}
		cover := ""
		if cm := reCoverSrc.FindStringSubmatch(inner); cm != nil {
			cover = c.absURL(cm[1])
		}
		result = append(result, SeasonAnime{
			MikanID:  mid,
			Title:    title,
			CoverURL: cover,
			Weekday:  -1,
		})
	}
	return result, nil
}

// FetchBangumiDetail fetches available fansub groups and RSS links for a Mikanani bangumi ID.
func (c *Client) FetchBangumiDetail(mikanID string) (*BangumiDetail, error) {
	u := fmt.Sprintf("%s/Home/Bangumi/%s", c.Mirror, url.PathEscape(mikanID))
	bodyBytes, err := c.getBytes(u)
	if err != nil {
		return nil, fmt.Errorf("拉取番剧字幕组列表失败: %w", err)
	}
	page := string(bodyBytes)

	detail := &BangumiDetail{
		MikanID:   mikanID,
		Subgroups: make([]SubgroupInfo, 0),
	}

	if bm := reBgmLink.FindStringSubmatch(page); bm != nil {
		detail.BgmID, _ = strconv.Atoi(bm[1])
	}
	if tm := reTitleTag.FindStringSubmatch(page); tm != nil {
		detail.Title = html.UnescapeString(strings.TrimSpace(tm[1]))
	}
	if pm := rePoster.FindStringSubmatch(page); pm != nil {
		detail.CoverURL = c.absURL(pm[1])
	}

	// Parse each subgroup block
	locs := reSubHeader.FindAllStringSubmatchIndex(page, -1)
	for i, loc := range locs {
		sgID := page[loc[2]:loc[3]]
		headerHTML := page[loc[4]:loc[5]]
		blockStart := loc[0]
		blockEnd := len(page)
		if i+1 < len(locs) {
			blockEnd = locs[i+1][0]
		}
		block := page[blockStart:blockEnd]

		sgName := "未知字幕组"
		if nm := reSubName.FindStringSubmatch(headerHTML); nm != nil {
			sgName = html.UnescapeString(strings.TrimSpace(nm[1]))
		} else if nm := reSubNameAlt.FindStringSubmatch(headerHTML); nm != nil {
			sgName = html.UnescapeString(strings.TrimSpace(nm[1]))
		}

		rssPath := fmt.Sprintf("/RSS/Bangumi?bangumiId=%s&subgroupid=%s", mikanID, sgID)
		if rm := reSubRSS.FindStringSubmatch(headerHTML); rm != nil {
			rssPath = html.UnescapeString(rm[1])
		}

		titles := reMagnetTitle.FindAllStringSubmatch(block, -1)
		latestTitle := ""
		latestEp := ""
		tagsMap := make(map[string]bool)
		if len(titles) > 0 {
			latestTitle = html.UnescapeString(strings.TrimSpace(titles[0][1]))
			parsed := renamer.ParseTitle(latestTitle)
			latestEp = parsed.Episode
			for _, tag := range ExtractReadableTags(latestTitle) {
				tagsMap[tag] = true
			}
		}
		tags := make([]string, 0, len(tagsMap))
		for k := range tagsMap {
			tags = append(tags, k)
		}
		sort.Strings(tags)

		detail.Subgroups = append(detail.Subgroups, SubgroupInfo{
			SubgroupID:   sgID,
			SubgroupName: sgName,
			RSSURL:       c.absURL(rssPath),
			LatestTitle:  latestTitle,
			LatestEp:     latestEp,
			SampleTags:   tags,
			ReleaseCount: len(titles),
		})
	}
	return detail, nil
}

// ExtractReadableTags turns torrent tags into friendly Chinese badges (language, resolution, codec, container, source).
func ExtractReadableTags(title string) []string {
	low := strings.ToLower(title)
	var tags []string
	add := func(t string) {
		for _, ex := range tags {
			if ex == t {
				return
			}
		}
		tags = append(tags, t)
	}

	// 1. Subtitle language
	switch {
	case strings.Contains(low, "简繁日") || strings.Contains(low, "繁简日"):
		add("简繁日字幕")
	case strings.Contains(low, "简繁") || strings.Contains(low, "繁简") || strings.Contains(low, "chs&cht") || strings.Contains(low, "chs_cht") || strings.Contains(low, "gb&big5") || strings.Contains(low, "sc&tc"):
		add("简繁字幕")
	case strings.Contains(low, "简日") || strings.Contains(low, "chs&jp") || strings.Contains(low, "chs_jp") || strings.Contains(low, "gb_jp") || strings.Contains(low, "jpsc"):
		add("简日双语")
	case strings.Contains(low, "繁日") || strings.Contains(low, "cht&jp") || strings.Contains(low, "cht_jp") || strings.Contains(low, "big5_jp") || strings.Contains(low, "jptc"):
		add("繁日双语")
	case strings.Contains(low, "简中") || strings.Contains(low, "简体") || strings.Contains(low, "chs") || strings.Contains(low, "gb") || strings.Contains(low, "[sc]"):
		add("简体中文")
	case strings.Contains(low, "繁中") || strings.Contains(low, "繁体") || strings.Contains(low, "cht") || strings.Contains(low, "big5") || strings.Contains(low, "[tc]"):
		add("繁体中文")
	}

	// Subtitle packaging
	switch {
	case strings.Contains(low, "内封") || strings.Contains(low, "內封"):
		add("内封字幕")
	case strings.Contains(low, "内嵌") || strings.Contains(low, "內嵌"):
		add("内嵌字幕")
	case strings.Contains(low, "外挂") || strings.Contains(low, "外掛"):
		add("外挂字幕")
	}

	// 2. Resolution
	switch {
	case strings.Contains(low, "2160p") || strings.Contains(low, "4k"):
		add("4K 2160P")
	case strings.Contains(low, "1080p") || strings.Contains(low, "1920x1080"):
		add("1080P")
	case strings.Contains(low, "720p"):
		add("720P")
	}

	// 3. Video codec & bit depth
	has10bit := strings.Contains(low, "10bit") || strings.Contains(low, "10-bit")
	switch {
	case strings.Contains(low, "hevc") || strings.Contains(low, "x265") || strings.Contains(low, "h265"):
		if has10bit {
			add("HEVC 10bit")
		} else {
			add("HEVC")
		}
	case strings.Contains(low, "av1"):
		add("AV1")
	case strings.Contains(low, "avc") || strings.Contains(low, "x264") || strings.Contains(low, "h264"):
		add("AVC")
	}

	// 4. Source & container
	switch {
	case strings.Contains(low, "bdrip"):
		add("BDRip")
	case strings.Contains(low, "webrip") || strings.Contains(low, "web-dl") || strings.Contains(low, "webdl"):
		add("WebRip")
	case strings.Contains(low, "baha"):
		add("巴哈源")
	case strings.Contains(low, "b-global") || strings.Contains(low, "bilibili"):
		add("B站源")
	}
	switch {
	case strings.Contains(low, "mkv"):
		add("MKV")
	case strings.Contains(low, "mp4"):
		add("MP4")
	}

	// 5. Revision tag (v2/v3)
	if m := reRevTag.FindStringSubmatch(title); len(m) > 1 {
		add("修订版 " + strings.ToLower(m[1]))
	}
	return tags
}

// RSS XML structures (compatible with Mikanani, DMHY, Nyaa, and standard RSS enclosures)
type rssDoc struct {
	Channel struct {
		Title string `xml:"title"`
		Items []struct {
			Title       string `xml:"title"`
			Link        string `xml:"link"`
			Description string `xml:"description"`
			GUID        string `xml:"guid"`
			PubDate     string `xml:"pubDate"`
			Torrent     struct {
				Link          string `xml:"link"`
				ContentLength int64  `xml:"contentLength"`
				PubDate       string `xml:"pubDate"`
			} `xml:"torrent"`
			Enclosure struct {
				URL    string `xml:"url,attr"`
				Length int64  `xml:"length,attr"`
				Type   string `xml:"type,attr"`
			} `xml:"enclosure"`
		} `xml:"item"`
	} `xml:"channel"`
}

var reMagnetHref = regexp.MustCompile(`(?i)magnet:\?xt=urn:btih:[a-z0-9]+[^"'\s<>]*`)

func (c *Client) FetchRSS(rssURL string) ([]RSSItem, error) {
	bodyBytes, err := c.getBytes(rssURL)
	if err != nil {
		return nil, fmt.Errorf("拉取订阅源失败: %w", err)
	}
	var doc rssDoc
	if err := xml.Unmarshal(bodyBytes, &doc); err != nil {
		return nil, fmt.Errorf("解析 RSS 内容失败: %w", err)
	}
	items := make([]RSSItem, 0, len(doc.Channel.Items))
	for _, it := range doc.Channel.Items {
		tURL := strings.TrimSpace(it.Enclosure.URL)
		if tURL == "" {
			tURL = strings.TrimSpace(it.Torrent.Link)
		}
		if tURL == "" {
			if m := reMagnetHref.FindString(it.Description); m != "" {
				tURL = html.UnescapeString(m)
			}
		}
		if tURL == "" {
			tURL = strings.TrimSpace(it.Link)
		}
		sizeBytes := it.Enclosure.Length
		if sizeBytes == 0 && it.Torrent.ContentLength > 0 {
			sizeBytes = it.Torrent.ContentLength
		}
		pubDate := strings.TrimSpace(it.PubDate)
		if pubDate == "" {
			pubDate = strings.TrimSpace(it.Torrent.PubDate)
		}
		hash := ""
		if m := reHash40.FindStringSubmatch(tURL + " " + it.Link + " " + it.GUID); m != nil {
			hash = strings.ToLower(m[1])
		}
		parsed := renamer.ParseTitle(it.Title)
		ver := renamer.ParseVersion(it.Title)
		items = append(items, RSSItem{
			Title:       strings.TrimSpace(it.Title),
			Link:        strings.TrimSpace(it.Link),
			TorrentURL:  tURL,
			TorrentHash: hash,
			SizeBytes:   sizeBytes,
			PubDate:     pubDate,
			EpisodeNum:  parsed.Episode,
			Version:     ver,
			Fansub:      parsed.Fansub,
			Tags:        ExtractReadableTags(it.Title),
		})
	}
	return items, nil
}

func (c *Client) DownloadTorrent(torrentURL string) ([]byte, error) {
	return c.getBytes(torrentURL)
}

var (
	reBatchTitle   = regexp.MustCompile(`(?i)(\b\d{1,2}\s*[-~]\s*\d{1,2}\b|合集|全集|batch|complete|bdrip|bdbox)`)
	reSpecialTitle = regexp.MustCompile(`(?i)(\bSP\b|\bOVA\b|\bOAD\b|\bPV\b|\bCM\b|预告|特典|总集篇|總集篇|NCOP|NCED)`)
)

// MatchItem evaluates whether an RSS release matches global + subscription preferences.
func MatchItem(title string, cfg db.Settings, rule db.FilterRule) (bool, string) {
	low := strings.ToLower(title)

	langPref := cfg.PreferredLang
	resPref := cfg.PreferredRes
	exBatch := cfg.ExcludeBatch
	exSpec := cfg.ExcludeSpecials

	if !rule.UseGlobal {
		if rule.PreferredLang != "" {
			langPref = rule.PreferredLang
		}
		if rule.PreferredRes != "" {
			resPref = rule.PreferredRes
		}
		exBatch = rule.ExcludeBatch
		exSpec = rule.ExcludeSpecials
	}

	if exBatch && reBatchTitle.MatchString(title) {
		return false, "跳过合集"
	}
	if exSpec && reSpecialTitle.MatchString(title) {
		return false, "跳过特典"
	}

	// Custom exclude keywords
	for _, kw := range rule.ExcludeKeywords {
		kw = strings.TrimSpace(kw)
		if kw != "" && strings.Contains(low, strings.ToLower(kw)) {
			return false, fmt.Sprintf("排除关键词：%s", kw)
		}
	}
	// Custom include keywords (if specified, at least one must match)
	if len(rule.IncludeKeywords) > 0 {
		hit := false
		for _, kw := range rule.IncludeKeywords {
			kw = strings.TrimSpace(kw)
			if kw != "" && strings.Contains(low, strings.ToLower(kw)) {
				hit = true
				break
			}
		}
		if !hit {
			return false, "未命中关键词"
		}
	}

	// Resolution preference
	switch resPref {
	case "4k":
		if !strings.Contains(low, "2160") && !strings.Contains(low, "4k") {
			return false, "非 4K"
		}
	case "1080p":
		if strings.Contains(low, "720p") || strings.Contains(low, "480p") {
			return false, "低于 1080P"
		}
	case "720p":
		if strings.Contains(low, "2160") || strings.Contains(low, "4k") {
			return false, "跳过 4K"
		}
	}

	// Language preference using boundary-aware matching
	isCHS := reLangCHS.MatchString(title)
	isCHT := reLangCHT.MatchString(title)
	isJP := reLangJP.MatchString(title)

	switch langPref {
	case "chs_jp":
		if isCHT && !isCHS {
			return false, "仅繁体"
		}
		if !isJP && isCHS {
			if strings.Contains(low, "仅简") || strings.Contains(low, "简中内嵌") {
				return true, "匹配简体"
			}
		}
	case "chs":
		if isCHT && !isCHS {
			return false, "仅繁体"
		}
	case "cht_jp":
		if isCHS && !isCHT {
			return false, "仅简体"
		}
	}

	return true, "符合偏好"
}
