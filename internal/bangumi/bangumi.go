package bangumi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"anicatcher/internal/db"
	"anicatcher/internal/winutil"
)

type SubjectInfo struct {
	ID            int     `json:"id"`
	Name          string  `json:"name"`
	NameCN        string  `json:"name_cn"`
	Summary       string  `json:"summary"`
	TotalEpisodes int     `json:"total_episodes"`
	Score         float64 `json:"score"`
	CoverURL      string  `json:"cover_url"`
	Date          string  `json:"date"`
}

func FetchSubject(bgmID int, cfg db.Settings) (*SubjectInfo, error) {
	if bgmID <= 0 {
		return nil, fmt.Errorf("invalid bgm id")
	}
	client := winutil.NewHTTPClient(cfg.ProxyMode, cfg.CustomProxy, 12*time.Second)
	req, err := http.NewRequest("GET", fmt.Sprintf("https://api.bgm.tv/v0/subjects/%d", bgmID), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "AniCatcher/1.0 (Windows Desktop)")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("bgm api status %d", resp.StatusCode)
	}
	var raw struct {
		ID            int    `json:"id"`
		Name          string `json:"name"`
		NameCN        string `json:"name_cn"`
		Summary       string `json:"summary"`
		Eps           int    `json:"eps"`
		TotalEpisodes int    `json:"total_episodes"`
		Date          string `json:"date"`
		Images        struct {
			Large  string `json:"large"`
			Common string `json:"common"`
		} `json:"images"`
		Rating struct {
			Score float64 `json:"score"`
		} `json:"rating"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return nil, err
	}
	total := raw.TotalEpisodes
	if total == 0 {
		total = raw.Eps
	}
	cover := raw.Images.Large
	if cover == "" {
		cover = raw.Images.Common
	}
	nameCN := strings.TrimSpace(raw.NameCN)
	if nameCN == "" {
		nameCN = strings.TrimSpace(raw.Name)
	}
	return &SubjectInfo{
		ID:            raw.ID,
		Name:          raw.Name,
		NameCN:        nameCN,
		Summary:       strings.TrimSpace(raw.Summary),
		TotalEpisodes: total,
		Score:         raw.Rating.Score,
		CoverURL:      cover,
		Date:          raw.Date,
	}, nil
}
