import { http, isMockMode, mockDelay } from "@shared/api";

export type Page = { number: number; url: string; width: number; height: number };

const MOCK_PAGES = 6;

// A drawn placeholder, so the reader can be tried without a backend.
function mockPage(number: number): Page {
  const svg = `<svg xmlns="http://www.w3.org/2000/svg" width="800" height="1200"><rect width="800" height="1200" fill="#1a1a2e"/><text x="400" y="640" font-size="160" text-anchor="middle" fill="#6b6b8a">${number}</text></svg>`;
  return { number, url: `data:image/svg+xml,${encodeURIComponent(svg)}`, width: 800, height: 1200 };
}

export const readingApi = {
  async getPages(sourceId: number): Promise<Page[]> {
    if (isMockMode()) {
      await mockDelay();
      return Array.from({ length: MOCK_PAGES }, (_, index) => mockPage(index + 1));
    }
    return http.get<Page[]>(`/sources/media/${sourceId}/pages`);
  },
};
