"use client";

import { useCallback, useEffect } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { ArrowLeftIcon } from "lucide-react";

import { catalogApi, RelatedAdaptationSection } from "@entities/catalog";
import {
  commentsApi,
  CommentsSection,
  EpisodeRating,
} from "@features/episode-interactions";
import { EpisodeList } from "@widgets/episode-list";
import { VideoPlayer } from "@widgets/video-player";
import { useAsyncData } from "@/shared/lib/use-async-data";
import { AsyncError, PageLoader } from "@/shared/ui";

const EPISODE_NUMBER = 1;

function WatchView({ id }: { id: number }) {
  const router = useRouter();
  const { data, isLoading, error, refetch } = useAsyncData(
    useCallback(async () => {
      const entry = await catalogApi.getCatalogEntry(id);
      if (!entry) return { entry: null };
      const [related, comments] = await Promise.all([
        entry.relatedId ? catalogApi.getCatalogEntry(entry.relatedId) : null,
        commentsApi.getEpisodeComments(EPISODE_NUMBER),
      ]);
      return { entry, related, comments };
    }, [id])
  );

  const belongsElsewhere = data?.entry ? "chapters" in data.entry : false;
  useEffect(() => {
    if (belongsElsewhere) router.replace(`/read/${id}`);
  }, [belongsElsewhere, id, router]);

  if (error) {
    return <AsyncError onRetry={refetch} />;
  }

  if (isLoading || !data || belongsElsewhere) {
    return <PageLoader />;
  }

  if (!data.entry) {
    return <p className="p-10 text-center text-sm text-ink-muted">This title does not exist.</p>;
  }

  const { entry, related, comments } = data;
  if ("chapters" in entry) return <PageLoader />;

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
            Episode {EPISODE_NUMBER}
          </h1>
          <p className="text-xs text-ink-faint">{entry.title} · Subbed</p>
        </div>
      </header>

      <div className="mx-auto max-w-5xl px-6 pb-10">
        <VideoPlayer title={entry.title} accentColor={entry.color} />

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
            <EpisodeList total={entry.episodes} />
            {related && <RelatedAdaptationSection related={related} />}
          </div>
        </div>
      </div>
    </div>
  );
}

export { WatchView };
