package main

import (
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/latiefahmad/ytbplus/internal/settings"
	"github.com/latiefahmad/ytbplus/youtube"
)

func TestExcludePodcastEpisodesSettingIsSearchableAndSaved(t *testing.T) {
	a := newTestApp(t)
	a.saver.Path = filepath.Join(t.TempDir(), "settings.json")
	if settings.Defaults().ExcludePodcastEpisodes {
		t.Fatal("the podcast filter is on by default")
	}
	a.router.Push("/settings")
	tt := ui.NewTester(a.view, 1000, 900)
	tt.Frame()

	if err := tt.Click("Search settings"); err != nil {
		t.Fatal(err)
	}
	tt.Type("podcast")
	tt.Frame()
	if !tt.HasText("Skip podcast episodes") {
		t.Fatalf("the podcast filter is not in Settings search: %q", tt.Texts())
	}
	if err := tt.Click("Exclude podcast episodes"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.settings.ExcludePodcastEpisodes {
		t.Fatal("the switch did not enable the podcast filter")
	}
	a.saver.Wait()
	if !settings.Load(a.saver.Path).ExcludePodcastEpisodes {
		t.Error("the podcast filter was not saved")
	}
}

func TestPodcastFilterHidesEpisodesOutsideTheirShow(t *testing.T) {
	a := newTestApp(t)
	a.saver.Path = filepath.Join(t.TempDir(), "settings.json")
	a.router.Push("/search")
	a.runSearch("play episode result", "")
	tt := ui.NewTester(a.view, 1000, 700)
	tt.Frame()
	if !tt.HasText("Find Me feat.Hina from miolly") {
		t.Fatalf("the episode result is missing with the filter off: %q", tt.Texts())
	}

	a.setExcludePodcastEpisodes(true)
	tt.Frame()
	if tt.HasText("Find Me feat.Hina from miolly") {
		t.Errorf("the episode result is still in the search: %q", tt.Texts())
	}
	if !tt.HasText("No playable tracks found") {
		t.Errorf("the search does not explain the empty result: %q", tt.Texts())
	}

	a.setExcludePodcastEpisodes(false)
	tt.Frame()
	if !tt.HasText("Find Me feat.Hina from miolly") {
		t.Errorf("the episode result did not come back: %q", tt.Texts())
	}
}

func TestPodcastFilterKeepsAShowAndItsQueue(t *testing.T) {
	a, r := tonesApp(t, 30)
	a.settings.ExcludePodcastEpisodes = true
	a.router.Push("/podcast/MPSPPLshow")
	tt := ui.NewTester(a.view, 1000, 700)
	tt.Frame()
	if !tt.HasText("Episode One") || !tt.HasText("Episode Two") {
		t.Fatalf("the show page hides its episodes: %q", tt.Texts())
	}

	if err := tt.Click("Episode Two"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.current.VideoID != "ep-2" || !r.asked("ep-2") {
		t.Fatalf("current=%s resolved=%v; want the episode to play", a.current.VideoID, r.ids)
	}
	if a.queue.find("ep-1") < 0 {
		t.Errorf("the next episode left the show's queue: %v", ids(a.queue.items))
	}

	a.advance()
	if a.current.VideoID != "ep-1" || !r.asked("ep-1") {
		t.Errorf("current=%s resolved=%v; want the show to go on", a.current.VideoID, r.ids)
	}
}

func TestPodcastFilterSkipsAnEpisodeInAMusicQueue(t *testing.T) {
	a, r := tonesApp(t, 30)
	a.settings.ExcludePodcastEpisodes = true
	song := youtube.MusicItem{VideoID: "song", Title: "Song"}
	episode := youtube.MusicItem{VideoID: "ep", Title: "Episode", Kind: youtube.KindEpisode}
	q := []youtube.MusicItem{song, episode}
	a.queue.replace(song, q, 0, "Album")
	a.podcastQueue = false
	a.start(song)

	a.advance()
	if r.asked("ep") {
		t.Error("the excluded episode's audio was resolved")
	}
	if a.playErr != podcastExcludedReason {
		t.Errorf("playErr = %q, want the podcast reason", a.playErr)
	}
	if a.notice != "Skipped Episode: it is a podcast episode" {
		t.Errorf("notice = %q", a.notice)
	}
}

func TestPodcastFilterFollowsTheQueue(t *testing.T) {
	a := newTestApp(t)
	a.settings.ExcludePodcastEpisodes = true
	episode := youtube.MusicItem{VideoID: "ep", Title: "Episode", Kind: youtube.KindEpisode}
	if got := a.playableItems([]youtube.MusicItem{episode}); len(got) != 0 {
		t.Errorf("a music queue would play %v", ids(got))
	}
	a.podcastQueue = true
	if got := a.playableItems([]youtube.MusicItem{episode}); len(got) != 1 {
		t.Errorf("a podcast queue dropped its episode: %v", ids(got))
	}
}

func TestEnablingPodcastFilterDropsFutureEpisodesFromAMusicQueue(t *testing.T) {
	a, _ := tonesApp(t, 30)
	a.saver.Path = filepath.Join(t.TempDir(), "settings.json")
	song := youtube.MusicItem{VideoID: "song", Title: "Song"}
	episode := youtube.MusicItem{VideoID: "ep", Title: "Episode", Kind: youtube.KindEpisode}
	q := []youtube.MusicItem{song, episode}
	a.play(song, q)
	if a.queue.find("ep") < 0 {
		t.Fatalf("the episode is missing before the filter is on: %v", ids(a.queue.items))
	}

	a.setExcludePodcastEpisodes(true)
	if a.queue.find("ep") >= 0 {
		t.Errorf("the future episode survived the filter: %v", ids(a.queue.items))
	}
	if a.current.VideoID != "song" {
		t.Errorf("the track playing changed to %q", a.current.VideoID)
	}
	a.saver.Wait()
	if !settings.Load(a.saver.Path).ExcludePodcastEpisodes {
		t.Error("the podcast filter was not saved")
	}
}
