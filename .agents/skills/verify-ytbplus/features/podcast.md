# Podcasts

A user opens a podcast show, reads its episodes and plays one. An episode left part-way through starts where it stopped the next time it plays, including after a restart. A setting keeps podcast episodes out of music without breaking a show the user opens.

## Sub-features

- `podcast-open` opens a show from search as a page with its description and newest episodes.
- `podcast-episodes` shows each episode's description, date and length, and loads older episodes.
- `podcast-play` plays an episode like a track, with the player bar, seeking and queue.
- `podcast-resume` remembers a part-heard episode across track changes and app restarts, and syncs progress through YouTube Music when signed in.
- `podcast-filter` searches Settings for `podcast`, toggles `Skip podcast episodes`, and saves it off by default. With it on, search, recommendations and autoplay hide episodes, a music queue drops them, and a show the user opened still lists its episodes and plays through them.

## How to get to it (user POV)

- Search for a show, then open its result.
- Click an episode to play it. Use the player bar or queue to control playback or choose another episode.
- Leave an episode part-way through, then play it again. It resumes at the saved position.
- When signed in, resume a podcast episode from another device. ytbplus uses the account position unless a newer local position exists.
- In Settings under Playback, turn on `Skip podcast episodes`. Search for an episode and it is gone; open a show and its episodes are still there and still play, one after another.

## Driving it with the headless tester

Preconditions:

- Run `scripts/doctor.sh` first.
- `TestEveryPageLoadsAndDraws` opens `/podcast/MPSPPLshow` and checks the show title, description and an episode.
- `youtube.TestPodcastShowListsItsEpisodes` checks the show's description, episode order and metadata, and that Show more uses the episode shelf continuation rather than the filter reload token.
- `TestAPodcastEpisodeComesBackWhereItStopped` uses a real tone through ffmpeg, plays an episode, changes tracks, reads its saved position from `playback.json`, then plays the episode again and checks that it resumes.
- `TestPodcastEpisodeSyncsResumeProgressWithTheAccount` checks account progress resume, local-position precedence, signed-out behavior and final progress reporting with a fake tracking endpoint.
- `TestExcludePodcastEpisodesSettingIsSearchableAndSaved` searches Settings for `podcast`, toggles the switch and reads the saved choice.
- `TestPodcastFilterHidesEpisodesOutsideTheirShow` searches for the episode top result `Find Me feat.Hina from miolly`, sees it hidden with the filter on and back with it off.
- `TestPodcastFilterKeepsAShowAndItsQueue` opens `/podcast/MPSPPLshow`, plays `Episode Two` and then `Episode One` with the filter on.
- `TestPodcastFilterSkipsAnEpisodeInAMusicQueue` and `TestEnablingPodcastFilterDropsFutureEpisodesFromAMusicQueue` cover an episode in a music queue: it is skipped before its audio is resolved, or dropped when the switch is turned on.
- `TestSettingsFileChangesApplyThePodcastFilterToTheQueue` writes `settings.json` while the app runs and checks the queue without a restart.

## Gotchas

- Episode duration comes from the show's episode row. Search-result rows do not provide it.
- Local resume positions are kept in ytbplus and take priority over YouTube Music's account progress. Signed-out playback does not read or write account progress.
- Native verification uses a signed-out YouTube Music session. Real-account progress sync and MPRIS remain unverified in the orb.
- The filter only knows an episode when YouTube labels it, through `MUSIC_VIDEO_TYPE_PODCAST_EPISODE` or an `MPED…` browse ID. An unlabelled episode can still play.
