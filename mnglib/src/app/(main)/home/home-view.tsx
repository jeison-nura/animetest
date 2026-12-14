"use client";

import { useCallback } from "react";

import {
  catalogApi,
  ContinueWatchingCard,
  MediaCard,
  type CatalogEntry,
} from "@entities/catalog";
import { ApiError } from "@shared/api";
import { useAsyncData } from "@/shared/lib/use-async-data";
import { AsyncError, PageLoader } from "@/shared/ui";
import { ContentRow } from "@widgets/content-row";
import { HeroCarousel } from "@features/home";
import { MyListButton } from "@features/my-list";

function saveButton(entry: CatalogEntry) {
  const kind = "chapters" in entry ? "manga" : "anime";
  return <MyListButton catalogId={entry.id} kind={kind} title={entry.title} />;
}

function HomeView() {
  const { data, isLoading, error, refetch } = useAsyncData(
    useCallback(async () => {
      const [slides, continueWatching, topPicks, trending, topManga] =
        await Promise.all([
          catalogApi.getHeroSlides(),
          // Visitors have no progress; that must not take the catalog down.
          catalogApi.getContinueWatching().catch((cause: unknown) => {
            if (cause instanceof ApiError && cause.status === 401) return [];
            throw cause;
          }),
          catalogApi.getTopPicks(),
          catalogApi.getTrending(),
          catalogApi.getTopManga(),
        ]);

      return { slides, continueWatching, topPicks, trending, topManga };
    }, [])
  );

  if (error) {
    return <AsyncError onRetry={refetch} />;
  }

  if (isLoading || !data) {
    return <PageLoader />;
  }

  return (
    <>
      <HeroCarousel slides={data.slides} />
      <div className="space-y-10 px-8 py-8">
        {data.continueWatching.length > 0 && (
          <ContentRow title="Continue Watching">
            {data.continueWatching.map((item) => (
              <ContinueWatchingCard key={item.id} item={item} />
            ))}
          </ContentRow>
        )}

        <ContentRow title="Top Picks For You">
          {data.topPicks.map((entry) => (
            <MediaCard key={entry.id} entry={entry} action={saveButton(entry)} />
          ))}
        </ContentRow>

        <ContentRow title="Trending Now">
          {data.trending.map((entry) => (
            <MediaCard key={entry.id} entry={entry} action={saveButton(entry)} />
          ))}
        </ContentRow>

        <ContentRow title="Top Manga">
          {data.topManga.map((entry) => (
            <MediaCard key={entry.id} entry={entry} action={saveButton(entry)} />
          ))}
        </ContentRow>
      </div>
    </>
  );
}

export { HomeView };
