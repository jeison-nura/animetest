import { http, isMockMode, mockDelay } from "@shared/api";

import type {
  AnimeEntry,
  CatalogEntry,
  HeroSlide,
  MangaEntry,
  WatchProgressItem,
} from "../model/types";
import * as catalogMocks from "./mock-catalog";

const MAX_IDS_PER_REQUEST = 100;

type ProgressRow = { catalogId: number; episode: string; progress: number };

export const catalogApi = {
  async getHeroSlides(): Promise<HeroSlide[]> {
    if (isMockMode()) {
      await mockDelay();
      return catalogMocks.getHeroSlides();
    }
    return http.get<HeroSlide[]>("/catalog/hero-slides");
  },

  async getContinueWatching(): Promise<WatchProgressItem[]> {
    if (isMockMode()) {
      await mockDelay();
      return catalogMocks.getContinueWatching();
    }
    const rows = await http.get<ProgressRow[]>("/me/continue-watching");
    const entries = await catalogApi.getEntries(rows.map((row) => row.catalogId));
    return rows.flatMap((row) => {
      const entry = entries.get(row.catalogId);
      if (!entry) return [];
      return {
        id: row.catalogId,
        catalogId: row.catalogId,
        title: entry.title,
        episode: row.episode,
        progress: row.progress,
        totalEps: "episodes" in entry ? entry.episodes : entry.chapters,
        color: entry.color,
      };
    });
  },

  /** Real backend only. Ids the catalog does not know are absent from the map. */
  async getEntries(ids: number[]): Promise<Map<number, CatalogEntry>> {
    const unique = [...new Set(ids)];
    const requests: Promise<CatalogEntry[]>[] = [];
    for (let start = 0; start < unique.length; start += MAX_IDS_PER_REQUEST) {
      const chunk = unique.slice(start, start + MAX_IDS_PER_REQUEST);
      requests.push(
        http.get<CatalogEntry[]>("/catalog/entries", { query: { ids: chunk.join(",") } })
      );
    }
    const entries = (await Promise.all(requests)).flat();
    return new Map(entries.map((entry) => [entry.id, entry]));
  },

  async getTopPicks(): Promise<AnimeEntry[]> {
    if (isMockMode()) {
      await mockDelay();
      return catalogMocks.getTopPicks();
    }
    return http.get<AnimeEntry[]>("/catalog/top-picks");
  },

  async getTrending(): Promise<AnimeEntry[]> {
    if (isMockMode()) {
      await mockDelay();
      return catalogMocks.getTrending();
    }
    return http.get<AnimeEntry[]>("/catalog/trending");
  },

  async getTopManga(): Promise<MangaEntry[]> {
    if (isMockMode()) {
      await mockDelay();
      return catalogMocks.getTopManga();
    }
    return http.get<MangaEntry[]>("/catalog/top-manga");
  },

  async getCatalogEntry(id: number): Promise<CatalogEntry | null> {
    if (isMockMode()) {
      await mockDelay();
      return catalogMocks.getCatalogEntry(id);
    }
    return http.get<CatalogEntry | null>(`/catalog/entries/${id}`);
  },
};
