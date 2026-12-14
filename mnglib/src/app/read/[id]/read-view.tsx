"use client";

import { useCallback, useEffect } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { ArrowLeftIcon } from "lucide-react";

import { catalogApi, RelatedAdaptationSection } from "@entities/catalog";
import { MangaReader } from "@widgets/manga-reader";
import { useAsyncData } from "@/shared/lib/use-async-data";
import { AsyncError, PageLoader } from "@/shared/ui";

const CHAPTER_NUMBER = 1;

function ReadView({ id }: { id: number }) {
  const router = useRouter();
  const { data, isLoading, error, refetch } = useAsyncData(
    useCallback(async () => {
      const entry = await catalogApi.getCatalogEntry(id);
      if (!entry) return { entry: null };
      const [related] = await Promise.all([
        entry.relatedId ? catalogApi.getCatalogEntry(entry.relatedId) : null,
      ]);
      return { entry, related };
    }, [id])
  );

  const belongsElsewhere = data?.entry ? !("chapters" in data.entry) : false;
  useEffect(() => {
    if (belongsElsewhere) router.replace(`/watch/${id}`);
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

  const { entry, related } = data;
  if (!("chapters" in entry)) return <PageLoader />;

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
            Chapter {CHAPTER_NUMBER}
          </h1>
          <p className="text-xs text-ink-faint">{entry.title} · Official</p>
        </div>
      </header>

      <div className="mx-auto max-w-5xl px-6 pb-10">
        <MangaReader
          title={entry.title}
          chapterLabel="Chapter 1"
          accentColor={entry.color}
        />
        {entry.description && (
          <p className="mx-auto mt-5 max-w-2xl text-center text-sm leading-relaxed text-ink-muted">
            {entry.description}
          </p>
        )}
        {related && <RelatedAdaptationSection related={related} />}
      </div>
    </div>
  );
}

export { ReadView };
