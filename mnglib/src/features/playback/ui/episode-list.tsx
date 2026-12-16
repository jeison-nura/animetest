"use client";

import { cn } from "@/shared/lib/cn";

type EpisodeListProps = {
  total: number;
  current: number;
  onSelect: (number: number) => void;
  unit?: "Episode" | "Chapter";
};

function EpisodeList({ total, current, onSelect, unit = "Episode" }: EpisodeListProps) {
  return (
    <section
      aria-label={`${unit}s`}
      className="rounded-xl border border-line-soft bg-card p-5"
    >
      <h3 className="mb-4 flex items-baseline justify-between font-display text-sm font-bold uppercase tracking-widest text-ink-faint">
        {unit}s
        <span className="text-[10px] font-semibold tracking-normal text-ink-ghost">
          {total} total
        </span>
      </h3>
      <div className="flex max-h-80 flex-wrap gap-2 overflow-y-auto">
        {Array.from({ length: total }, (_, index) => {
          const episode = index + 1;
          const isActive = episode === current;

          return (
            <button
              key={episode}
              type="button"
              aria-pressed={isActive}
              aria-label={`${unit} ${episode}`}
              onClick={() => onSelect(episode)}
              className={cn(
                "flex size-9 items-center justify-center rounded-lg border text-xs font-semibold transition-colors duration-200",
                isActive
                  ? "border-brand bg-brand text-white"
                  : "border-line-strong bg-line text-ink-muted hover:border-brand/40 hover:text-ink"
              )}
            >
              {episode}
            </button>
          );
        })}
      </div>
    </section>
  );
}

export { EpisodeList };
