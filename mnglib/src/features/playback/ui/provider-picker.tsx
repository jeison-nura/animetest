"use client";

import { Button } from "@/shared/ui";

import type { Source } from "../api/playback-api";

type ProviderPickerProps = {
  sources: Source[];
  selectedId: number;
  onSelect: (id: number) => void;
};

function ProviderPicker({ sources, selectedId, onSelect }: ProviderPickerProps) {
  return (
    <div role="group" aria-label="Providers" className="flex flex-wrap gap-2">
      {sources.map((source) => (
        <Button
          key={source.id}
          size="sm"
          variant={source.id === selectedId ? "default" : "outline"}
          aria-pressed={source.id === selectedId}
          onClick={() => onSelect(source.id)}
        >
          {[source.providerName, source.language, source.quality && `${source.quality}p`]
            .filter(Boolean)
            .join(" · ")}
        </Button>
      ))}
    </div>
  );
}

export { ProviderPicker };
