import { userApi } from "@entities/user";
import { http, isMockMode, mockDelay } from "@shared/api";

export type ListKind = "anime" | "manga";

let mockSaved: Set<number> | null = null;

async function mockList(): Promise<Set<number>> {
  if (!mockSaved) {
    const lists = await Promise.all([userApi.getMyAnimeList(), userApi.getMyMangaList()]);
    mockSaved = new Set(lists.flat().map((item) => item.entry.id));
  }
  return mockSaved;
}

export const myListApi = {
  /** Catalog ids in the user's list, whatever their status. */
  async list(): Promise<number[]> {
    if (isMockMode()) return [...(await mockList())];
    const rows = await Promise.all(
      (["anime", "manga"] as const).map((kind) =>
        http.get<{ catalogId: number }[]>(`/me/lists/${kind}`)
      )
    );
    return rows.flat().map((row) => row.catalogId);
  },

  /** Saves as planned: only call it for a title that is not listed yet. */
  async add(catalogId: number, kind: ListKind): Promise<void> {
    if (isMockMode()) {
      await mockDelay();
      (await mockList()).add(catalogId);
      return;
    }
    await http.post<void>("/me/lists", { body: { catalogId, kind, status: "planned" } });
  },

  async remove(catalogId: number): Promise<void> {
    if (isMockMode()) {
      await mockDelay();
      (await mockList()).delete(catalogId);
      return;
    }
    await http.delete<void>(`/me/lists/${catalogId}`);
  },
};
