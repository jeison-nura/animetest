import { http, isMockMode, mockDelay } from "@shared/api";

export type ReviewStatus = "pending_review" | "approved" | "rejected" | "taken_down";
export type Decision = "approve" | "reject" | "takedown";

export type ReviewItem = {
  id: number;
  providerName?: string;
  entryId: number;
  kind: "episode" | "chapter";
  number: number;
  title?: string;
  language: string;
  format: string;
  status: "processing" | "ready" | "failed" | "taken_down";
  externalUrl?: string;
  reviewReason?: string;
};

export const moderationApi = {
  async list(review: ReviewStatus): Promise<ReviewItem[]> {
    if (isMockMode()) {
      await mockDelay();
      return [];
    }
    return http.get<ReviewItem[]>("/admin/sources", { query: { review } });
  },

  async decide(id: number, decision: Decision, reason?: string): Promise<void> {
    if (isMockMode()) {
      await mockDelay();
      return;
    }
    await http.post<void>(`/admin/sources/${id}/${decision}`, {
      body: reason === undefined ? undefined : { reason },
    });
  },
};
