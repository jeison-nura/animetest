"use client";

import { useCallback, useRef, useState } from "react";

import { useAsyncData } from "@/shared/lib/use-async-data";
import { AsyncError, PageLoader } from "@/shared/ui";

import { playbackApi, type Source } from "../api/playback-api";
import { ProviderPicker } from "./provider-picker";
import { VideoPlayer } from "./video-player";

type EpisodePlayerProps = {
  entryId: number;
  episode: number;
  title: string;
  startAtPercent?: number;
};

/** Providers for one episode, the first selected, and its player. Key it by episode. */
function EpisodePlayer({ entryId, episode, title, startAtPercent = 0 }: EpisodePlayerProps) {
  const [chosen, setChosen] = useState<number | null>(null);
  const [position, setPosition] = useState(startAtPercent);
  const latest = useRef(startAtPercent);
  const { data, isLoading, error, refetch } = useAsyncData(
    useCallback(() => playbackApi.listSources(entryId, episode), [entryId, episode])
  );

  if (error) return <AsyncError error={error} onRetry={refetch} />;
  if (isLoading || !data) return <PageLoader />;
  if (data.length === 0) {
    return (
      <p className="flex aspect-video w-full items-center justify-center rounded-xl border border-line-soft bg-card text-sm text-ink-muted">
        No source is available for this episode yet.
      </p>
    );
  }

  const selected = data.find((source) => source.id === chosen) ?? data[0];

  function save(source: Source, progress: number) {
    latest.current = progress;
    // Losing one update is harmless; the next one carries the position.
    playbackApi
      .saveProgress({
        catalogId: entryId,
        episode: `Episode ${episode}`,
        progress,
        provider: source.providerName ?? "",
      })
      .catch(() => {});
  }

  return (
    <div className="space-y-3">
      <VideoPlayer
        key={selected.id}
        sourceId={selected.id}
        title={title}
        startAtPercent={position}
        onProgress={(progress) => save(selected, progress)}
      />
      <ProviderPicker
        sources={data}
        selectedId={selected.id}
        onSelect={(id) => {
          setPosition(latest.current); // switching keeps your place
          setChosen(id);
        }}
      />
    </div>
  );
}

export { EpisodePlayer };
