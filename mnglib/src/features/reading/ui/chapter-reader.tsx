"use client";

import { useCallback, useEffect, useRef, useState } from "react";

import { playbackApi, ProviderPicker, type Source } from "@features/playback";
import { ApiError } from "@shared/api";
import { useAsyncData } from "@/shared/lib/use-async-data";
import { AsyncError, PageLoader } from "@/shared/ui";

import { readingApi, type Page } from "../api/reading-api";
import { PageReader } from "./page-reader";

const REFRESH_COOLDOWN_MS = 30_000;

type ChapterReaderProps = {
  entryId: number;
  chapter: number;
  title: string;
  startPercent?: number;
};

/** Providers for one chapter and the reader of the chosen one. Key it by chapter. */
function ChapterReader({ entryId, chapter, title, startPercent = 0 }: ChapterReaderProps) {
  const [chosen, setChosen] = useState<number | null>(null);
  const [position, setPosition] = useState(startPercent);
  const latest = useRef(startPercent);
  const { data, isLoading, error, refetch } = useAsyncData(
    useCallback(() => playbackApi.listSources(entryId, chapter, "chapter"), [entryId, chapter])
  );

  if (error) return <AsyncError error={error} onRetry={refetch} />;
  if (isLoading || !data) return <PageLoader />;
  if (data.length === 0) {
    return (
      <p className="p-10 text-center text-sm text-ink-muted">
        No source is available for this chapter yet.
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
        episode: `Chapter ${chapter}`,
        progress,
        provider: source.providerName ?? "",
      })
      .catch(() => {});
  }

  return (
    <div className="space-y-4">
      <ProviderPicker
        sources={data}
        selectedId={selected.id}
        onSelect={(id) => {
          setPosition(latest.current); // switching keeps your place
          setChosen(id);
        }}
      />
      <SourcePages
        key={selected.id}
        source={selected}
        title={title}
        startPercent={position}
        onProgress={(progress) => save(selected, progress)}
      />
    </div>
  );
}

/** Every page of one source, for the admin to check before approving. */
function PagePreview({ sourceId, title }: { sourceId: number; title: string }) {
  return (
    <SourcePages source={{ id: sourceId, language: "", format: "images" }} title={title} startPercent={0} onProgress={() => {}} />
  );
}

type SourcePagesProps = {
  source: Source;
  title: string;
  startPercent: number;
  onProgress: (percent: number) => void;
};

type Content = { pages: Page[] } | { link: string } | { message: string };

function SourcePages({ source, title, startPercent, onProgress }: SourcePagesProps) {
  const [content, setContent] = useState<Content | null>(null);
  const [attempt, setAttempt] = useState(0);
  const refreshedAt = useRef(0);

  useEffect(() => {
    let cancelled = false;
    const request: Promise<Content> =
      source.format === "link"
        ? playbackApi.getStream(source.id).then((grant) => ({ link: grant.url }))
        : readingApi.getPages(source.id).then((pages) => ({ pages }));

    request
      .then((result) => !cancelled && setContent(result))
      .catch((cause: unknown) => {
        const gone = cause instanceof ApiError && cause.status === 404;
        if (!cancelled) {
          setContent({
            message: gone
              ? "This source is no longer available."
              : "The chapter could not be loaded. Try again.",
          });
        }
      });
    return () => {
      cancelled = true;
    };
  }, [source.id, source.format, attempt]);

  // A broken image usually means its signed URL expired: ask for new ones.
  function refresh() {
    if (Date.now() - refreshedAt.current < REFRESH_COOLDOWN_MS) return;
    refreshedAt.current = Date.now();
    setAttempt((value) => value + 1);
  }

  if (!content) return <PageLoader />;
  if ("message" in content) {
    return (
      <p role="alert" className="p-10 text-center text-sm text-ink-muted">
        {content.message}
      </p>
    );
  }
  if ("link" in content) {
    return (
      <p className="p-10 text-center">
        <a href={content.link} target="_blank" rel="noreferrer noopener" className="text-sm font-semibold text-brand-light underline">
          Open chapter on the provider&apos;s site
        </a>
      </p>
    );
  }
  return (
    <PageReader
      pages={content.pages}
      title={title}
      startPercent={startPercent}
      onProgress={onProgress}
      onImageError={refresh}
    />
  );
}

export { ChapterReader, PagePreview };
