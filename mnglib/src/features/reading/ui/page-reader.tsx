"use client";

/* eslint-disable @next/next/no-img-element -- signed URLs expire and point at private storage, so the image optimizer cannot fetch them */
import { useEffect, useState, type KeyboardEvent, type TouchEvent } from "react";
import { ChevronLeftIcon, ChevronRightIcon } from "lucide-react";

import { cn } from "@/shared/lib/cn";
import { Button } from "@/shared/ui";

import type { Page } from "../api/reading-api";

const SWIPE_PIXELS = 50;
const MODES = [
  { key: "single", label: "Single Page" },
  { key: "longStrip", label: "Long Strip" },
] as const;

type PageReaderProps = {
  pages: Page[];
  title: string;
  /** Percentage to resume from; a finished chapter starts over. */
  startPercent?: number;
  onProgress?: (percent: number) => void;
  onImageError?: () => void;
};

function PageReader({ pages, title, startPercent = 0, onProgress, onImageError }: PageReaderProps) {
  const [mode, setMode] = useState<(typeof MODES)[number]["key"]>("single");
  const [index, setIndex] = useState(() =>
    startPercent > 0 && startPercent < 95
      ? Math.max(0, Math.round((startPercent / 100) * pages.length) - 1)
      : 0
  );
  const [touchX, setTouchX] = useState(0);

  const single = mode === "single";
  const page = pages[Math.min(index, pages.length - 1)];
  const next = pages[index + 1];

  // Fetch the next page ahead so turning feels instant.
  useEffect(() => {
    if (single && next) new window.Image().src = next.url;
  }, [single, next]);

  function turn(step: number) {
    const target = Math.min(Math.max(index + step, 0), pages.length - 1);
    if (target === index) return;
    setIndex(target);
    onProgress?.(Math.round(((target + 1) / pages.length) * 100));
  }

  function handleKeyDown(event: KeyboardEvent) {
    if (event.key === "ArrowLeft") turn(-1);
    if (event.key === "ArrowRight") turn(1);
  }

  function handleTouchEnd(event: TouchEvent) {
    const moved = event.changedTouches[0].clientX - touchX;
    if (Math.abs(moved) >= SWIPE_PIXELS) turn(moved < 0 ? 1 : -1);
  }

  const image = (shown: Page, lazy: boolean) => (
    <img
      key={shown.number}
      src={shown.url}
      alt={`${title}, page ${shown.number}`}
      width={shown.width}
      height={shown.height}
      loading={lazy ? "lazy" : "eager"}
      onError={onImageError}
      className="h-auto w-full"
    />
  );

  return (
    <div className="flex flex-col items-center gap-4">
      <div role="group" aria-label="Reading mode" className="flex gap-2">
        {MODES.map(({ key, label }) => (
          <Button
            key={key}
            size="sm"
            variant={key === mode ? "default" : "outline"}
            aria-pressed={key === mode}
            onClick={() => setMode(key)}
          >
            {label}
          </Button>
        ))}
      </div>

      {single ? (
        <>
          <div
            tabIndex={0}
            data-testid="page"
            aria-label={`Page ${page.number}, use arrow keys or swipe to turn`}
            onKeyDown={handleKeyDown}
            onTouchStart={(event) => setTouchX(event.changedTouches[0].clientX)}
            onTouchEnd={handleTouchEnd}
            className={cn(
              "w-full max-w-2xl overflow-hidden rounded-xl border border-line-soft",
              "focus:outline-hidden focus-visible:ring-1 focus-visible:ring-ring"
            )}
          >
            {image(page, false)}
          </div>
          <div className="flex w-full max-w-md items-center justify-between">
            <Button size="sm" variant="outline" aria-label="Previous page" disabled={index === 0} onClick={() => turn(-1)}>
              <ChevronLeftIcon size={16} />
            </Button>
            <p className="text-sm text-ink-muted" aria-live="polite">
              Page {page.number} of {pages.length}
            </p>
            <Button size="sm" variant="outline" aria-label="Next page" disabled={index === pages.length - 1} onClick={() => turn(1)}>
              <ChevronRightIcon size={16} />
            </Button>
          </div>
        </>
      ) : (
        // shortcut: the long strip does not record progress, add an observer if readers ask.
        <div className="flex w-full max-w-2xl flex-col">
          {pages.map((shown) => image(shown, true))}
        </div>
      )}
    </div>
  );
}

export { PageReader };
