"use client";

import { useCallback, useEffect, useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { ArrowLeftIcon } from "lucide-react";

import { catalogApi, RelatedAdaptationSection } from "@entities/catalog";
import {
  commentsApi,
  CommentsSection,
  EpisodeRating,
} from "@features/episode-interactions";
import { EpisodeList, EpisodePlayer, playbackApi } from "@features/playback";
import { useAsyncData } from "@/shared/lib/use-async-data";
import { AsyncError, PageLoader } from "@/shared/ui";

// Comments are still sample data, not tied to an episode.
const COMMENTS_EPISODE = 1;

function WatchView({ id }: { id: number }) {
  const router = useRouter();
  const [picked, setPicked] = useState<number | null>(null);
  const { data, isLoading, error, refetch } = useAsyncData(
    useCallback(async () => {
      const entry = await catalogApi.getCatalogEntry(id);
      if (!entry) return { entry: null };
      const [related, comments, resume] = await Promise.all([
        entry.relatedId ? catalogApi.getCatalogEntry(entry.relatedId) : null,
        commentsApi.getEpisodeComments(COMMENTS_EPISODE),
        // Losing the saved position must not stop playback.
        playbackApi.getResume(id).catch(() => null),
      ]);
      return { entry, related, comments, resume };
    }, [id])
  );

  const belongsElsewhere = data?.entry ? "chapters" in data.entry : false;
  useEffect(() => {
    if (belongsElsewhere) router.replace(`/read/${id}`);
  }, [belongsElsewhere, id, router]);

  if (error) {
    return <AsyncError error={error} onRetry={refetch} />;
  }

  if (isLoading || !data || belongsElsewhere) {
    return <PageLoader />;
  }

  if (!data.entry) {
    return <p className="p-10 text-center text-sm text-ink-muted">This title does not exist.</p>;
  }

  const { entry, related, comments, resume } = data;
  if ("chapters" in entry) return <PageLoader />;
  const episode = picked ?? Math.min(resume?.episode ?? 1, entry.episodes);

  return (
    <div className="min-h-screen bg-night">
      <header className="flex items-center gap-3 px-6 py-4">
        <Link
          href="/home"
          aria-label="Back to home"
          className="flex size-9 items-center justify-center rounded-full border border-white/10 bg-white/5 text-ink transition-colors duration-200 hover:bg-white/10"
        >
          <ArrowLeftIcon size={16} />
        </Link>
        <div>
          <h1 className="font-display text-lg font-bold text-white">
            Episode {episode}
          </h1>
          <p className="text-xs text-ink-faint">{entry.title}</p>
        </div>
      </header>

      <div className="mx-auto max-w-5xl px-6 pb-10">
        <EpisodePlayer
          key={episode}
          entryId={id}
          episode={episode}
          title={`${entry.title}, episode ${episode}`}
          startAtPercent={resume?.episode === episode ? resume.progress : 0}
        />

        <div className="mt-8 grid gap-8 lg:grid-cols-[1fr_300px]">
          <div className="min-w-0 space-y-8">
            {entry.description && (
              <p className="text-sm leading-relaxed text-ink-muted">
                {entry.description}
              </p>
            )}
            <EpisodeRating />
            <CommentsSection initialComments={comments ?? []} />
          </div>

          <div className="space-y-6">
            <EpisodeList total={entry.episodes} current={episode} onSelect={setPicked} />
            {related && <RelatedAdaptationSection related={related} />}
          </div>
        </div>
      </div>
    </div>
  );
}

export { WatchView };
