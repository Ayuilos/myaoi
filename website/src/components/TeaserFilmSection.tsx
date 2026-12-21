import { Button } from "@ui-sdk/solid/button"
import { createEffect, createSignal, Show, untrack } from "solid-js"
import { copy, locale } from "../lib/store"

export function TeaserFilmPlayer(props: { compact?: boolean }) {
  let videoEl: HTMLVideoElement | undefined
  const [muted, setMuted] = createSignal(true)
  const [playing, setPlaying] = createSignal(true)

  const videoSrc = () =>
    locale() === "zh" ? "/video/myaoi-teaser-zh.mp4" : "/video/myaoi-teaser-en.mp4"
  const posterSrc = () =>
    locale() === "zh"
      ? "/video/myaoi-teaser-zh-poster.jpg"
      : "/video/myaoi-teaser-en-poster.jpg"

  const canDriveMedia = () =>
    typeof navigator === "undefined" || !/jsdom/i.test(navigator.userAgent)

  createEffect(
    () => muted(),
    (isMuted) => {
      if (videoEl) {
        videoEl.muted = isMuted
      }
    }
  )

  createEffect(
    () => videoSrc(),
    () => {
      if (!videoEl) return
      videoEl.muted = untrack(muted)
      if (!canDriveMedia()) return
      try {
        if (untrack(playing)) {
          videoEl.play?.()?.catch?.(() => {})
        } else {
          videoEl.pause?.()
        }
      } catch {
        // autoplay may be restricted by browser policy
      }
    }
  )

  const togglePlay = () => {
    const nextPlaying = !playing()
    setPlaying(nextPlaying)
    if (!videoEl || !canDriveMedia()) return
    try {
      if (nextPlaying) {
        videoEl.play?.()?.catch?.(() => {})
      } else {
        videoEl.pause?.()
      }
    } catch {
      // ignore playback errors
    }
  }

  const toggleMute = () => {
    const nextMuted = !muted()
    setMuted(nextMuted)
    if (!nextMuted) {
      setPlaying(true)
    }
    if (!videoEl) return
    videoEl.muted = nextMuted
    if (!canDriveMedia()) return
    try {
      if (!nextMuted) {
        videoEl.currentTime = 0
        videoEl.play?.()?.catch?.(() => {})
      }
    } catch {
      // ignore playback errors
    }
  }

  const replay = () => {
    setPlaying(true)
    if (!videoEl || !canDriveMedia()) return
    try {
      videoEl.currentTime = 0
      videoEl.play?.()?.catch?.(() => {})
    } catch {
      // ignore playback errors
    }
  }

  return (
    <div class={props.compact ? "teaser-film-frame teaser-film-frame-compact" : "teaser-film-frame"}>
      <video
        ref={videoEl}
        class="teaser-film-video"
        src={videoSrc()}
        poster={posterSrc()}
        autoplay
        loop
        muted={muted()}
        playsinline
        preload="metadata"
        aria-label={copy().filmTitle}
        onClick={togglePlay}
        onPlay={() => setPlaying(true)}
        onPause={() => setPlaying(false)}
      />

      <Show when={!playing()}>
        <div class="teaser-film-paused-badge" aria-hidden="true">
          <svg width="24" height="24" viewBox="0 0 24 24" fill="currentColor">
            <path d="M8 5.14v14l11-7-11-7z" />
          </svg>
        </div>
      </Show>

      <div class="teaser-film-controls">
        <Button
          class="teaser-film-btn"
          aria-pressed={playing() ? "false" : "true"}
          onClick={togglePlay}
        >
          <span>{playing() ? copy().filmPause : copy().filmPlay}</span>
        </Button>
        <Button
          class="teaser-film-btn"
          aria-pressed={muted() ? "false" : "true"}
          onClick={toggleMute}
        >
          <span>{muted() ? copy().filmUnmute : copy().filmMute}</span>
        </Button>
        <Button class="teaser-film-btn" onClick={replay}>
          <span>{copy().filmReplay}</span>
        </Button>
      </div>
    </div>
  )
}

export function TeaserFilmSection() {
  return (
    <section id="film" class="apple-band apple-band-white teaser-film-band">
      <div class="container">
        <div class="chapter-head teaser-film-head">
          <div class="chapter-kicker">{copy().filmKicker}</div>
          <h2 class="chapter-title">{copy().filmTitle}</h2>
          <p class="chapter-desc">{copy().filmDesc}</p>
        </div>

        <TeaserFilmPlayer />
      </div>
    </section>
  )
}
