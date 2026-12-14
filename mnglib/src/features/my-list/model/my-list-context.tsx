"use client";

import { createContext, useCallback, useContext, useState, type ReactNode } from "react";

import { ApiError } from "@shared/api";
import { useAsyncData } from "@/shared/lib/use-async-data";

import { myListApi } from "../api/my-list-api";

type MyList = {
  /** False until the list is known, so a saved status is never overwritten. */
  isReady: boolean;
  isVisitor: boolean;
  has: (catalogId: number) => boolean;
  setSaved: (catalogId: number, saved: boolean) => void;
};

const MyListContext = createContext<MyList>({
  isReady: false,
  isVisitor: false,
  has: () => false,
  setSaved: () => {},
});

/** Loads the list once for every button below it. */
function MyListProvider({ children }: { children: ReactNode }) {
  const { data, error } = useAsyncData(myListApi.list);
  const [changes, setChanges] = useState<ReadonlyMap<number, boolean>>(new Map());
  const isVisitor = error instanceof ApiError && error.status === 401;

  const has = (catalogId: number) =>
    changes.get(catalogId) ?? data?.includes(catalogId) ?? false;
  const setSaved = useCallback((catalogId: number, saved: boolean) => {
    setChanges((current) => new Map(current).set(catalogId, saved));
  }, []);

  return (
    <MyListContext.Provider
      value={{ isReady: data !== null || isVisitor, isVisitor, has, setSaved }}
    >
      {children}
    </MyListContext.Provider>
  );
}

const useMyList = () => useContext(MyListContext);

export { MyListProvider, useMyList };
