"use client";

import { useEffect, useRef, useState, type SyntheticEvent } from "react";

import { apiUrl, ApiError, tokenStorage } from "@shared/api";

import { playbackApi } from "../api/playback-api";

const SAVE_EVERY_SECONDS = 10;
const RECOVERY_COOLDOWN_MS = 30_000;
const UNAVAILABLE = "This source is no longer available.";
const FAILED = "The video could not be played. Try again.";
const UNSUPPORTED = "This browser cannot play the video. Update it or use another one.";

type VideoPlayerProps = {
  sourceId: number;
  title: string;
  /** Percentage to resume from; a finished episode starts over. */
  startAtPercent?: number;
  onProgress?: (percent: number) => void;
};

type View = { kind: "video" } | { kind: "link"; url: string } | { kind: "message"; text: string };

function VideoPlayer({ sourceId, title, startAtPercent = 0, onProgress }: VideoPlayerProps) {
  const videoRef = useRef<HTMLVideoElement>(null);
  const lastSaved = useRef(0);
  const [view, setView] = useState<View>({ kind: "video" });

  useEffect(() => {
    let cancelled = false;
    let cleanUp = () => {};
    const video = videoRef.current;

    async function start() {
      const grant = await playbackApi.getStream(sourceId);
      if (cancelled) return;
      if (grant.format === "link") return setView({ kind: "link", url: grant.url });
      if (grant.format === "mock") {
        return setView({ kind: "message", text: "Demo mode: connect the backend to play video." });
      }

      const { default: Hls } = await import("hls.js");
      if (cancelled || !video) return;
      if (!Hls.isSupported()) return setView({ kind: "message", text: UNSUPPORTED });

      const apiRoot = apiUrl("/");
      const hls = new Hls({
        // Playlists need the token; signed media URLs must not receive it.
        xhrSetup: (xhr: XMLHttpRequest, url: string) => {
          if (!url.startsWith(apiRoot)) return;
          xhr.open("GET", url, true);
          const token = tokenStorage.get();
          if (token) xhr.setRequestHeader("Authorization", `Bearer ${token}`);
        },
      });
      cleanUp = () => hls.destroy();

      let recoveredAt = 0;
      hls.on(Hls.Events.ERROR, (_event, data) => {
        if (!data.fatal) return;
        if (Date.now() - recoveredAt < RECOVERY_COOLDOWN_MS) {
          return setView({ kind: "message", text: FAILED });
        }
        recoveredAt = Date.now();
        if (data.type === Hls.ErrorTypes.MEDIA_ERROR) return hls.recoverMediaError();
        // Expired token or signed URLs: a new grant refreshes both.
        const position = video.currentTime;
        playbackApi
          .getStream(sourceId)
          .then((fresh) => {
            if (cancelled) return;
            hls.once(Hls.Events.MANIFEST_PARSED, () => {
              video.currentTime = position;
            });
            hls.loadSource(apiUrl(fresh.url));
          })
          .catch(() => setView({ kind: "message", text: UNAVAILABLE }));
      });

      hls.loadSource(apiUrl(grant.url));
      hls.attachMedia(video);
    }

    start().catch((cause: unknown) => {
      if (cancelled) return;
      const gone = cause instanceof ApiError && cause.status === 404;
      setView({ kind: "message", text: gone ? UNAVAILABLE : FAILED });
    });

    return () => {
      cancelled = true;
      cleanUp();
    };
  }, [sourceId]);

  function report(video: HTMLVideoElement) {
    if (!video.duration) return;
    const percent = Math.min(100, Math.round((video.currentTime / video.duration) * 100));
    lastSaved.current = video.currentTime;
    if (percent > 0) onProgress?.(percent);
  }

  function handleTimeUpdate(event: SyntheticEvent<HTMLVideoElement>) {
    if (Math.abs(event.currentTarget.currentTime - lastSaved.current) >= SAVE_EVERY_SECONDS) {
      report(event.currentTarget);
    }
  }

  function handleLoadedMetadata(event: SyntheticEvent<HTMLVideoElement>) {
    const video = event.currentTarget;
    if (startAtPercent > 0 && startAtPercent < 95 && video.currentTime === 0) {
      video.currentTime = (video.duration * startAtPercent) / 100;
      lastSaved.current = video.currentTime;
    }
  }

  if (view.kind !== "video") {
    return (
      <div className="flex aspect-video w-full items-center justify-center rounded-xl border border-line-soft bg-card p-6 text-center">
        {view.kind === "link" ? (
          <a
            href={view.url}
            target="_blank"
            rel="noreferrer noopener"
            className="text-sm font-semibold text-brand-light underline"
          >
            Open episode on the provider&apos;s site
          </a>
        ) : (
          <p role="alert" className="text-sm text-ink-muted">{view.text}</p>
        )}
      </div>
    );
  }

  return (
    <video
      ref={videoRef}
      aria-label={title}
      controls
      playsInline
      className="aspect-video w-full rounded-xl border border-line-soft bg-black"
      onLoadedMetadata={handleLoadedMetadata}
      onTimeUpdate={handleTimeUpdate}
      onPause={(event) => report(event.currentTarget)}
      onEnded={(event) => report(event.currentTarget)}
    />
  );
}

export { VideoPlayer };
