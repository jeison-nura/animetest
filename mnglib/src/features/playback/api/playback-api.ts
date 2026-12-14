import { http, isMockMode, mockDelay } from "@shared/api";

export type Source = {
  id: number;
  providerName?: string;
  language: string;
  quality?: string;
};

export type StreamGrant = {
  format: "hls" | "link" | "mock";
  url: string;
};

export type ProgressUpdate = {
  catalogId: number;
  episode: string;
  progress: number;
  provider: string;
};

export type Resume = { episode: number; progress: number };

type ProgressRow = { catalogId: number; episode: string; progress: number };

export const playbackApi = {
  async listSources(entryId: number, episode: number): Promise<Source[]> {
    if (isMockMode()) {
      await mockDelay();
      return [{ id: 0, providerName: "Demo", language: "es" }];
    }
    return http.get<Source[]>(`/sources/entry/${entryId}`, {
      query: { kind: "episode", number: episode },
    });
  },

  async getStream(sourceId: number): Promise<StreamGrant> {
    if (isMockMode()) {
      await mockDelay();
      return { format: "mock", url: "" };
    }
    return http.get<StreamGrant>(`/sources/media/${sourceId}/stream`);
  },

  async getResume(catalogId: number): Promise<Resume | null> {
    if (isMockMode()) return null;
    const rows = await http.get<ProgressRow[]>("/me/continue-watching");
    const row = rows.find((candidate) => candidate.catalogId === catalogId);
    const episode = Number(/^Episode (\d+)$/.exec(row?.episode ?? "")?.[1]);
    return row && episode > 0 ? { episode, progress: row.progress } : null;
  },

  async saveProgress(update: ProgressUpdate): Promise<void> {
    if (isMockMode()) return;
    await http.post<void>("/me/progress", { body: update });
  },
};
