"use client";

import { useCallback, useEffect, useState } from "react";

type AsyncData<TData> = {
  data: TData | null;
  isLoading: boolean;
  error: Error | null;
  refetch: () => void;
};

type Result<TData> = {
  fetcher: (() => Promise<TData>) | null;
  reloadToken: number;
  data: TData | null;
  error: Error | null;
};

export function useAsyncData<TData>(
  fetcher: () => Promise<TData>
): AsyncData<TData> {
  const [result, setResult] = useState<Result<TData>>({
    fetcher: null,
    reloadToken: -1,
    data: null,
    error: null,
  });
  const [reloadToken, setReloadToken] = useState(0);

  const refetch = useCallback(() => {
    setReloadToken((token) => token + 1);
  }, []);

  useEffect(() => {
    let isCancelled = false;
    fetcher()
      .then((result) => {
        if (!isCancelled) {
          setResult({ fetcher, reloadToken, data: result, error: null });
        }
      })
      .catch((cause: unknown) => {
        if (!isCancelled) {
          setResult({
            fetcher,
            reloadToken,
            data: null,
            error: cause instanceof Error ? cause : new Error(String(cause)),
          });
        }
      });

    return () => {
      isCancelled = true;
    };
  }, [fetcher, reloadToken]);

  const isLoading = result.fetcher !== fetcher || result.reloadToken !== reloadToken;
  return {
    data: result.data,
    isLoading,
    error: isLoading ? null : result.error,
    refetch,
  };
}
