import { isMockMode, mockDelay } from "@shared/api";

import type { EpisodeComment } from "../model/types";
import * as commentsMocks from "./mock-comments";

export const commentsApi = {
  async getEpisodeComments(episodeId: number): Promise<EpisodeComment[]> {
    if (isMockMode()) {
      await mockDelay();
      return commentsMocks.getEpisodeComments();
    }
    // No comments service yet.
    void episodeId;
    return [];
  },
};
