"use client";

import { useState } from "react";
import { useRouter } from "next/navigation";
import { CheckIcon, PlusIcon, TriangleAlertIcon } from "lucide-react";

import { cn } from "@/shared/lib/cn";

import { myListApi, type ListKind } from "../api/my-list-api";
import { useMyList } from "../model/my-list-context";

type MyListButtonProps = {
  catalogId: number;
  kind: ListKind;
  title: string;
  /** `card` is the round icon over a cover, `hero` carries its own text. */
  variant?: "card" | "hero";
};

function MyListButton({ catalogId, kind, title, variant = "card" }: MyListButtonProps) {
  const router = useRouter();
  const { isReady, isVisitor, has, setSaved } = useMyList();
  const [isPending, setIsPending] = useState(false);
  const [failed, setFailed] = useState(false);
  const saved = has(catalogId);
  const Icon = failed ? TriangleAlertIcon : saved ? CheckIcon : PlusIcon;

  async function toggle() {
    if (isVisitor) {
      router.push("/login");
      return;
    }
    setIsPending(true);
    setFailed(false);
    try {
      await (saved ? myListApi.remove(catalogId) : myListApi.add(catalogId, kind));
      setSaved(catalogId, !saved);
    } catch {
      setFailed(true);
    } finally {
      setIsPending(false);
    }
  }

  const label = failed
    ? "Could not update My List. Try again"
    : saved
      ? `Remove ${title} from My List`
      : `Add ${title} to My List`;

  return (
    <button
      type="button"
      onClick={toggle}
      disabled={!isReady || isPending}
      aria-pressed={saved}
      aria-label={variant === "card" ? label : undefined}
      title={variant === "card" ? label : undefined}
      className={cn(
        "flex items-center justify-center transition disabled:cursor-default",
        variant === "card"
          ? "size-7 rounded-full bg-black/65 opacity-0 focus-visible:opacity-100 group-hover:opacity-100 aria-pressed:opacity-100"
          : "gap-2 rounded-xl border border-white/10 bg-white/[0.07] px-6 py-3 font-display text-sm font-semibold text-white hover:bg-white/10"
      )}
    >
      <Icon
        size={variant === "card" ? 12 : 15}
        className={failed ? "text-red-400" : saved && variant === "card" ? "text-brand-light" : "text-white"}
      />
      {variant === "hero" && (failed ? "Try again" : saved ? "In My List" : "Add to List")}
    </button>
  );
}

export { MyListButton };
