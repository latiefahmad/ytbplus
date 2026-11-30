package main

import (
	"github.com/egoist/mygo/ui"

	"github.com/latiefahmad/ytbplus/m3"
	"github.com/latiefahmad/ytbplus/youtube"
)

const podcastExcludedReason = "Podcast episodes are skipped."

// podcastExcludes reports whether the item is a podcast episode the user asked
// to leave out. Songs and music videos are never matched.
func (a *app) podcastExcludes(item youtube.MusicItem) bool {
	return a.settings.ExcludePodcastEpisodes && item.IsEpisode()
}

// setExcludePodcastEpisodes saves the user's choice and applies it to the
// queue and the page.
func (a *app) setExcludePodcastEpisodes(enabled bool) {
	if a.settings.ExcludePodcastEpisodes == enabled {
		return
	}
	a.settings.ExcludePodcastEpisodes = enabled
	a.saveSettings()
	a.podcastFilterChanged()
}

// podcastFilterChanged applies the setting as it now is. An episode already
// playing is never stopped, as with the AI filter.
func (a *app) podcastFilterChanged() {
	a.applyItemFilters()
	// The Related tab may have been read with the old choice; read it again
	// when the player is open so its episodes follow the setting.
	r := &a.nowPlaying.related
	if r.videoID != "" {
		r.load.stop()
		r.videoID, r.items, r.tracks, r.err = "", nil, nil, ""
		a.loadPanel()
	}
}

// podcastFilterCard controls whether ytbplus skips podcast episodes.
func (a *app) podcastFilterCard(c *ui.Context) {
	a.settingsCard(c, "Podcasts", m3.IconMic, func() {
		ui.Row(c).Gap(16).AlignItems(ui.Center).Children(func() {
			settingLabel(c, "Skip podcast episodes",
				"Skip episodes of podcasts in search, recommendations and autoplay. A podcast's page and your History still show their episodes, so a show you open plays as usual.").Grow(1)
			on := a.settings.ExcludePodcastEpisodes
			if m3.Switch(c, &on, "Exclude podcast episodes").Changed() {
				a.setExcludePodcastEpisodes(on)
			}
		})
	})
}
