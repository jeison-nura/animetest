import { http, isMockMode, mockDelay } from "@shared/api";

import { catalogApi } from "@entities/catalog/api/catalog-api";
import type { AnimeEntry, CatalogEntry, MangaEntry } from "@entities/catalog";
import { getInitials } from "@/shared/lib/get-initials";

import type {
  Achievement,
  ActivityItem,
  GenreAffinity,
  ProfileStat,
  User,
  UserListEntry,
  UserProfileSettings,
} from "../model/types";
import * as userMocks from "./mock-user";

type ListRow = { catalogId: number; status: string };

// The backend stores list rows only; titles and covers live in the catalog.
async function getList<TEntry extends CatalogEntry>(
  kind: "anime" | "manga"
): Promise<UserListEntry<TEntry>[]> {
  const rows = await http.get<ListRow[]>(`/me/lists/${kind}`);
  const entries = await catalogApi.getEntries(rows.map((row) => row.catalogId));
  return rows.flatMap((row) => {
    const entry = entries.get(row.catalogId) as TEntry | undefined;
    const { status } = row;
    if (!entry || (status !== "completed" && status !== "inProgress" && status !== "planned")) return [];
    return { entry, status };
  });
}

export const userApi = {
  async getProfile(): Promise<User> {
    if (isMockMode()) {
      await mockDelay();
      return userMocks.getProfile();
    }
    const user = await http.get<User>("/me/profile");
    return { ...user, initials: getInitials(user.username, 2).toUpperCase() };
  },

  async getProfileStats(): Promise<ProfileStat[]> {
    if (isMockMode()) {
      await mockDelay();
      return userMocks.getProfileStats();
    }
    return http.get<ProfileStat[]>("/me/profile/stats");
  },

  async getGenreAffinities(): Promise<GenreAffinity[]> {
    if (isMockMode()) {
      await mockDelay();
      return userMocks.getGenreAffinities();
    }
    return http.get<GenreAffinity[]>("/me/profile/genre-affinities");
  },

  async getRecentActivity(): Promise<ActivityItem[]> {
    if (isMockMode()) {
      await mockDelay();
      return userMocks.getRecentActivity();
    }
    return http.get<ActivityItem[]>("/me/activity/recent");
  },

  async getWatchHistory(): Promise<ActivityItem[]> {
    if (isMockMode()) {
      await mockDelay();
      return userMocks.getWatchHistory();
    }
    return http.get<ActivityItem[]>("/me/activity/history");
  },

  async getAchievements(): Promise<Achievement[]> {
    if (isMockMode()) {
      await mockDelay();
      return userMocks.getAchievements();
    }
    return http.get<Achievement[]>("/me/achievements");
  },

  async getProfileSettings(): Promise<UserProfileSettings> {
    if (isMockMode()) {
      await mockDelay();
      return userMocks.getProfileSettings();
    }
    return http.get<UserProfileSettings>("/me/settings");
  },

  async getMyAnimeList(): Promise<UserListEntry<AnimeEntry>[]> {
    if (isMockMode()) {
      await mockDelay();
      return userMocks.getMyAnimeList();
    }
    return getList<AnimeEntry>("anime");
  },

  async getMyMangaList(): Promise<UserListEntry<MangaEntry>[]> {
    if (isMockMode()) {
      await mockDelay();
      return userMocks.getMyMangaList();
    }
    return getList<MangaEntry>("manga");
  },
};
