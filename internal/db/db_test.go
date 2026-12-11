package db

import "testing"

func TestSoftClearAndDistinctCountAndV2Replace(t *testing.T) {
	store, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	subID, err := store.CreateSubscription(Subscription{
		MikanID:       "9999",
		Title:         "Demo",
		TitleCN:       "演示番剧",
		RSSURL:        "https://mikanani.me/RSS/Bangumi?bangumiId=9999",
		TotalEpisodes: 2,
	})
	if err != nil {
		t.Fatal(err)
	}

	_, err = store.CreateEpisode(Episode{
		SubID:       subID,
		Title:       "[Group] Demo - 01.mkv",
		EpisodeNum:  "01",
		TorrentHash: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		Status:      "archived",
		Version:     1,
	})
	if err != nil {
		t.Fatal(err)
	}

	// Same episode v1 should be deduplicated, v2 should be allowed when allowV2Replace=true
	if !store.EpisodeExists(subID, "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", "", "01", 1, true) {
		t.Fatalf("expected v1 ep 01 to be considered existing")
	}
	if store.EpisodeExists(subID, "cccccccccccccccccccccccccccccccccccccccc", "", "01", 2, true) {
		t.Fatalf("expected v2 ep 01 to be allowed for replacement")
	}

	// Add v2 of episode 01: distinct completed count must still be 1 (not 2!)
	_, _ = store.CreateEpisode(Episode{
		SubID:       subID,
		Title:       "[Group] Demo - 01v2.mkv",
		EpisodeNum:  "01",
		TorrentHash: "cccccccccccccccccccccccccccccccccccccccc",
		Status:      "archived",
		Version:     2,
	})
	if cnt := store.CountDistinctCompletedEpisodes(subID); cnt != 1 {
		t.Fatalf("expected distinct completed count = 1, got %d", cnt)
	}

	// Soft-clear finished downloads: listDownloads (hidden=false) should be empty,
	// but dedup and subscription DownloadedCount MUST remain intact!
	if err := store.ClearFinishedEpisodes(); err != nil {
		t.Fatal(err)
	}
	visible, _ := store.ListEpisodes(0, 50)
	if len(visible) != 0 {
		t.Fatalf("expected 0 visible downloads after soft-clear, got %d", len(visible))
	}
	allSubEps, _ := store.ListEpisodes(subID, 50, true)
	if len(allSubEps) != 2 {
		t.Fatalf("expected 2 total episodes preserved for workbench, got %d", len(allSubEps))
	}
	if !store.EpisodeExists(subID, "", "", "01", 2, true) {
		t.Fatalf("expected dedup to remain active after ClearFinishedEpisodes")
	}
	subs, _ := store.ListSubscriptions("all")
	if len(subs) != 1 || subs[0].DownloadedCount != 1 {
		t.Fatalf("expected DownloadedCount=1 preserved after soft-clear, got %+v", subs)
	}
}
