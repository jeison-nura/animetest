import { act, renderHook, waitFor } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

import { useAsyncData } from "./use-async-data";

describe("useAsyncData", () => {
  it("loads data and refreshes with the latest fetcher when it changes", async () => {
    const first = vi.fn().mockResolvedValue("first");
    const second = vi.fn().mockResolvedValue("second");
    const { result, rerender } = renderHook(
      ({ fetcher }) => useAsyncData(fetcher),
      { initialProps: { fetcher: first } }
    );

    expect(result.current.isLoading).toBe(true);
    await waitFor(() => expect(result.current.data).toBe("first"));

    rerender({ fetcher: second });
    expect(result.current.isLoading).toBe(true);
    await waitFor(() => expect(result.current.data).toBe("second"));
    expect(second).toHaveBeenCalledOnce();
  });

  it("ignores an obsolete response when refetch starts", async () => {
    let resolveFirst: (value: string) => void = () => {};
    const fetcher = vi.fn()
      .mockImplementationOnce(() => new Promise<string>((resolve) => { resolveFirst = resolve; }))
      .mockResolvedValueOnce("new");
    const { result } = renderHook(() => useAsyncData(fetcher));

    act(() => result.current.refetch());
    await waitFor(() => expect(result.current.data).toBe("new"));
    act(() => resolveFirst("old"));
    expect(result.current.data).toBe("new");
  });
});
