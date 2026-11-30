package main

import (
	"context"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/latiefahmad/ytbplus/internal/lru"
	"github.com/latiefahmad/ytbplus/youtube"
)

const (
	// aiFilterCacheLimit bounds the labels remembered for this run.
	aiFilterCacheLimit = 512
	// aiLookupTimeout keeps a label that YouTube will not answer from holding
	// a track for long. A failed lookup plays the track rather than stopping
	// music the user chose.
	aiLookupTimeout = 10 * time.Second
	// maxAIRefills bounds new recommendation batches when none of their
	// songs can play. Every track already in the queue is still checked.
	maxAIRefills = 3
)

// aiFilterState remembers what YouTube said about each video. Background
// lookup writes it and the main thread reads it while building playback.
type aiFilterState struct {
	mu      sync.Mutex
	cache   *lru.Cache[string, youtube.AIDisclosure]
	version uint64
}

func newAIFilter() aiFilterState {
	return aiFilterState{cache: lru.New[string, youtube.AIDisclosure](aiFilterCacheLimit)}
}

func (s *aiFilterState) get(videoID string) (youtube.AIDisclosure, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cache == nil {
		return youtube.AIUnknown, false
	}
	return s.cache.Get(videoID)
}

func (s *aiFilterState) put(videoID string, status youtube.AIDisclosure) bool {
	if videoID == "" || status == youtube.AIUnknown {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cache == nil {
		s.cache = lru.New[string, youtube.AIDisclosure](aiFilterCacheLimit)
	}
	if old, ok := s.cache.Peek(videoID); ok && old == status {
		return false
	}
	s.cache.Put(videoID, status)
	s.version++
	return true
}

func (s *aiFilterState) generation() uint64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.version
}

// isMusicTrack reports whether item is a song or music video rather than an
// album, playlist, artist, or podcast episode.
func isMusicTrack(item youtube.MusicItem) bool {
	return item.Target().Kind == youtube.TargetTrack && !item.IsEpisode()
}

// aiDisclosure returns the best label known for item: the one stored with it
// or the one this run looked up.
func (a *app) aiDisclosure(item youtube.MusicItem) youtube.AIDisclosure {
	if item.AIDisclosure != youtube.AIUnknown {
		return item.AIDisclosure
	}
	if status, ok := a.aiFilter.get(item.VideoID); ok {
		return status
	}
	return youtube.AIUnknown
}

// aiExcludes reports whether the item is a song YouTube marks as made with
// AI. Unknown labels are never treated as human-made, but they also cannot be
// excluded reliably.
func (a *app) aiExcludes(item youtube.MusicItem) bool {
	return a.settings.ExcludeAIGenerated && isMusicTrack(item) &&
		a.aiDisclosure(item) == youtube.AIAlteredOrGenerated
}

// excludesItem applies the user's choices to a track: a song YouTube marks as
// made with AI, a song by a blocked artist, or a podcast episode when the user
// asked for those to stay out.
func (a *app) excludesItem(item youtube.MusicItem) bool {
	return a.aiExcludes(item) || a.artistBlocks(item) || a.podcastExcludes(item)
}

// playbackExcludes applies the choices that stop a track from playing. A
// podcast's own queue keeps its episodes.
func (a *app) playbackExcludes(item youtube.MusicItem) bool {
	return a.aiExcludes(item) || a.artistBlocks(item) || a.podcastPlaybackExcludes(item)
}

// podcastPlaybackExcludes reports whether the item is an episode the podcast
// filter keeps out of this queue.
func (a *app) podcastPlaybackExcludes(item youtube.MusicItem) bool {
	return a.podcastExcludes(item) && !a.podcastQueue
}

// mediaExcludes applies the filters that hide an item even from the pages that
// keep a blocked artist's songs: AI songs and podcast episodes.
func (a *app) mediaExcludes(item youtube.MusicItem) bool {
	return a.aiExcludes(item) || a.podcastExcludes(item)
}

// filtering reports whether any setting can exclude an item.
func (a *app) filtering() bool {
	return a.settings.ExcludeAIGenerated || len(a.settings.BlockedArtists) > 0 || a.settings.ExcludePodcastEpisodes
}

// visibleItems drops the items the lists and suggestions hide: AI songs whose
// label is known, blocked artists' songs, and podcast episodes when the user
// asked for those to stay out. Browse and search responses do not carry the AI
// label, so only labels learned through a player lookup are known here.
func (a *app) visibleItems(items []youtube.MusicItem) []youtube.MusicItem {
	if !a.filtering() {
		return items
	}
	return filterItems(items, a.excludesItem)
}

// playableItems drops the items this queue will not play. A podcast's own
// queue keeps its episodes.
func (a *app) playableItems(items []youtube.MusicItem) []youtube.MusicItem {
	if !a.filtering() {
		return items
	}
	return filterItems(items, a.playbackExcludes)
}

// filterItems keeps the items exclude accepts.
func filterItems(items []youtube.MusicItem, exclude func(youtube.MusicItem) bool) []youtube.MusicItem {
	kept := make([]youtube.MusicItem, 0, len(items))
	for _, item := range items {
		if !exclude(item) {
			kept = append(kept, item)
		}
	}
	return kept
}

// rememberAIDisclosure records a lookup and updates the queue for future
// checks. It runs on the main thread.
func (a *app) rememberAIDisclosure(videoID string, status youtube.AIDisclosure) {
	if a.aiFilter.put(videoID, status) {
		a.page.rowsDirty = true
	}
	if status == youtube.AIUnknown {
		return
	}
	a.queue.each(func(item *youtube.MusicItem) {
		if item.VideoID == videoID {
			item.AIDisclosure = status
		}
	})
	if a.current.VideoID == videoID {
		a.current.AIDisclosure = status
	}
}

// setExcludeAIGenerated saves the user's choice and applies it to the current
// queue and page. The track already playing is never stopped by turning the
// filter on.
func (a *app) setExcludeAIGenerated(enabled bool) {
	if a.settings.ExcludeAIGenerated == enabled {
		return
	}
	a.settings.ExcludeAIGenerated = enabled
	a.saveSettings()
	a.applyItemFilters()
}

// applyItemFilters applies every exclusion the settings now ask for to the
// queue and the page.
func (a *app) applyItemFilters() {
	if a.filtering() {
		a.queue.dropExcluded(a.playbackExcludes)
	} else if a.playErr == aiExcludedReason || a.playErr == blockedReason || a.playErr == podcastExcludedReason {
		a.playErr, a.rawPlayErr = "", ""
	}
	a.page.rowsDirty = true
	a.queueChanged()
	a.refresh()
}

// checkFiltersBeforePlay skips an excluded track, or starts the AI lookup that
// must finish before an unknown one can play. It reports whether it took over.
func (a *app) checkFiltersBeforePlay(item youtube.MusicItem, startAt time.Duration, changed bool) bool {
	if a.playbackExcludes(item) {
		a.skipExcluded(item)
		return true
	}
	if !a.settings.ExcludeAIGenerated || !isMusicTrack(item) || a.aiDisclosure(item) != youtube.AIUnknown {
		return false
	}
	client := a.client()
	videoID := item.VideoID
	startTask(a, &a.aiCheck, aiLookupTimeout, func(ctx context.Context) (youtube.AIDisclosure, error) {
		if err := ctx.Err(); err != nil {
			return youtube.AIUnknown, err
		}
		// Like stream resolution, checking a newly chosen track replaces
		// the old audio off the main thread, including any held preload.
		a.player.Stop()
		return client.AIDisclosure(ctx, videoID)
	}, func(status youtube.AIDisclosure, err error) {
		if err != nil {
			log.Printf("playback: AI disclosure unavailable video_id=%s: %v", videoID, err)
			status = youtube.AIUnknown
		}
		a.rememberAIDisclosure(videoID, status)
		if a.settings.ExcludeAIGenerated && status == youtube.AIAlteredOrGenerated {
			a.skipExcluded(item)
			return
		}
		a.startTrackNow(item, startAt, changed)
	})
	return true
}

const aiExcludedReason = "YouTube marks this song as made with AI."

// excludedReason says why the item is skipped: the playback error, and the
// end of the notice that follows "Skipped <title>: ".
func (a *app) excludedReason(item youtube.MusicItem) (reason, notice string) {
	if a.artistBlocks(item) {
		return blockedReason, "you blocked this artist"
	}
	if a.podcastExcludes(item) {
		return podcastExcludedReason, "it is a podcast episode"
	}
	return aiExcludedReason, "YouTube marks it as made with AI"
}

// skipExcluded looks through the whole queue for an allowed or unchecked
// track. A full pass bounds repeat queues; new recommendation batches have
// their own limit so exclusions never exhaust the playback failure budget.
func (a *app) skipExcluded(item youtube.MusicItem) {
	title := strings.TrimSpace(item.Title)
	if title == "" {
		title = "This song"
	}
	reason, why := a.excludedReason(item)
	a.notice = "Skipped " + title + ": " + why
	for range a.queue.len() {
		next, ok := a.queue.next(a.settings.AutoPlay, a.repeat)
		if !ok {
			if a.settings.AutoPlay && a.aiRefills < maxAIRefills {
				a.aiRefills++
				a.playErr, a.rawPlayErr = reason, reason
				a.upNext.waiting = true
				a.finishEpisodeProgress(false)
				a.player.Stop()
				a.syncSystemMedia()
				a.ensureUpNext()
				return
			}
			break
		}
		candidate := a.queue.moveTo(next)
		if !a.playbackExcludes(candidate) {
			a.startTrack(candidate, true)
			return
		}
	}
	a.current = a.queue.current()
	a.total = parseDuration(a.current.Duration)
	a.scrub = 0
	a.playErr, a.rawPlayErr = reason, reason
	a.stopAtQueueEnd()
}
