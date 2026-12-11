package renamer

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseVersionAndBuildDir(t *testing.T) {
	if v := ParseVersion("[LoliHouse] Anime - 05v2 [1080p].mkv"); v != 2 {
		t.Fatalf("expected v2, got %d", v)
	}
	if v := ParseVersion("[ANi] Anime - 05 [1080P].mp4"); v != 1 {
		t.Fatalf("expected v1, got %d", v)
	}
	dir := BuildAnimeDir(`D:\Ani`, `Re:Zero ...  `)
	if filepath.Base(dir) != "Re Zero" {
		t.Fatalf("unexpected anime dir base: %q", filepath.Base(dir))
	}
}

func TestArchiveAllEpisodeFilesBatchAndScan(t *testing.T) {
	tmp := t.TempDir()
	srcDir := filepath.Join(tmp, "_downloading", "sub_1", "Pack")
	if err := os.MkdirAll(srcDir, 0o755); err != nil {
		t.Fatal(err)
	}
	ep1 := filepath.Join(srcDir, "[LoliHouse] DemoShow - 01 [1080p].mkv")
	ep2 := filepath.Join(srcDir, "[LoliHouse] DemoShow - 02 [1080p].mkv")
	sub1 := filepath.Join(srcDir, "[LoliHouse] DemoShow - 01 [1080p].sc.ass")
	sub2 := filepath.Join(srcDir, "[LoliHouse] DemoShow - 02 [1080p].tc.ass")
	for _, f := range []string{ep1, ep2, sub1, sub2} {
		if err := os.WriteFile(f, []byte("dummy-media-content"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	items, err := ArchiveAllEpisodeFiles([]string{ep1, ep2, sub1, sub2}, tmp, "测试番剧", 1, 0, "LoliHouse", "media", "move")
	if err != nil {
		t.Fatalf("archive batch failed: %v", err)
	}
	if len(items) != 2 {
		t.Fatalf("expected 2 archived videos, got %d", len(items))
	}
	// Verify companion subtitles moved alongside matching episodes
	wantSub1 := filepath.Join(tmp, "测试番剧", "Season 01", "测试番剧 - S01E01.sc.ass")
	wantSub2 := filepath.Join(tmp, "测试番剧", "Season 01", "测试番剧 - S01E02.tc.ass")
	for _, p := range []string{wantSub1, wantSub2} {
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("expected subtitle at %s: %v", p, err)
		}
	}
	CleanupEmptyDirs(srcDir, filepath.Join(tmp, "_downloading"))
	if _, err := os.Stat(srcDir); !os.IsNotExist(err) {
		t.Fatalf("expected empty batch dir cleaned up")
	}

	scanned, err := ScanLocalEpisodes(tmp, "测试番剧", 1)
	if err != nil {
		t.Fatalf("scan local failed: %v", err)
	}
	if len(scanned) != 2 || scanned[0].EpisodeNum != "01" || scanned[1].EpisodeNum != "02" {
		t.Fatalf("unexpected scanned episodes: %+v", scanned)
	}
}
