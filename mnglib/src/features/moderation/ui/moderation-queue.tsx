"use client";

import { useCallback, useState } from "react";

import { VideoPlayer } from "@features/playback";
import { PagePreview } from "@features/reading";
import { ApiError } from "@shared/api";
import { useAsyncData } from "@/shared/lib/use-async-data";
import { AsyncError, Button, PageLoader, Textarea } from "@/shared/ui";

import {
  moderationApi,
  type Decision,
  type ReviewItem,
  type ReviewStatus,
} from "../api/moderation-api";

const FILTERS: { status: ReviewStatus; label: string }[] = [
  { status: "pending_review", label: "Pending" },
  { status: "approved", label: "Approved" },
  { status: "rejected", label: "Rejected" },
  { status: "taken_down", label: "Taken down" },
];

const FORBIDDEN = "You need the admin role to moderate sources.";

function failureMessage(error: unknown): string {
  if (error instanceof ApiError && error.status === 403) {
    return "Not allowed: you need the admin role, and nobody approves their own source.";
  }
  if (error instanceof ApiError && error.status === 409) {
    return "The source changed or is still processing. Reload and try again.";
  }
  return "The decision could not be saved. Try again.";
}

export function ModerationQueue() {
  const [status, setStatus] = useState<ReviewStatus>("pending_review");
  const [failure, setFailure] = useState<string | null>(null);
  const { data, isLoading, error, refetch } = useAsyncData(
    useCallback(() => moderationApi.list(status), [status])
  );

  async function decide(id: number, decision: Decision, reason?: string) {
    setFailure(null);
    try {
      await moderationApi.decide(id, decision, reason);
      refetch();
    } catch (cause) {
      setFailure(failureMessage(cause));
    }
  }

  if (error instanceof ApiError && error.status === 403) {
    return <p role="alert" className="p-6 text-sm text-ink-muted">{FORBIDDEN}</p>;
  }

  return (
    <section className="mx-auto flex max-w-3xl flex-col gap-4 p-6">
      <h1 className="text-xl font-semibold text-ink">Moderation</h1>
      <div className="flex flex-wrap gap-2">
        {FILTERS.map((filter) => (
          <Button
            key={filter.status}
            size="sm"
            variant={filter.status === status ? "default" : "outline"}
            aria-pressed={filter.status === status}
            onClick={() => {
              setFailure(null);
              setStatus(filter.status);
            }}
          >
            {filter.label}
          </Button>
        ))}
      </div>
      {failure && <p role="alert" className="text-sm text-destructive">{failure}</p>}
      {error ? (
        <AsyncError error={error} onRetry={refetch} />
      ) : isLoading || !data ? (
        <PageLoader />
      ) : data.length === 0 ? (
        <p className="text-sm text-ink-muted">Nothing here.</p>
      ) : (
        <ul className="flex flex-col gap-3">
          {data.map((item) => (
            <SourceRow key={item.id} item={item} status={status} onDecide={decide} />
          ))}
        </ul>
      )}
    </section>
  );
}

type SourceRowProps = {
  item: ReviewItem;
  status: ReviewStatus;
  onDecide: (id: number, decision: Decision, reason?: string) => Promise<void>;
};

function SourceRow({ item, status, onDecide }: SourceRowProps) {
  const [withReason, setWithReason] = useState<"reject" | "takedown" | null>(null);
  const [reason, setReason] = useState("");
  const [previewing, setPreviewing] = useState(false);
  const canPreview = item.status === "ready" && item.format !== "link";

  return (
    <li className="flex flex-col gap-3 rounded-xl border border-line-strong bg-card p-4">
      <div>
        <p className="font-medium text-ink">
          {item.providerName ?? "Unknown provider"}
          {item.title ? ` · ${item.title}` : ""}
        </p>
        <p className="text-xs text-ink-muted">
          Entry {item.entryId} · {item.kind} {item.number} · {item.language} · {item.format} · {item.status}
        </p>
        {item.externalUrl && (
          <a
            href={item.externalUrl}
            target="_blank"
            rel="noreferrer noopener"
            className="text-xs break-all text-brand-light underline"
          >
            {item.externalUrl}
          </a>
        )}
        {item.reviewReason && <p className="text-xs text-ink-soft">Reason: {item.reviewReason}</p>}
      </div>

      {canPreview &&
        (previewing ? (
          item.format === "images" ? (
            <PagePreview sourceId={item.id} title={`Preview of ${item.providerName ?? "source"}`} />
          ) : (
            <VideoPlayer sourceId={item.id} title={`Preview of ${item.providerName ?? "source"}`} />
          )
        ) : (
          <Button size="sm" variant="secondary" className="self-start" onClick={() => setPreviewing(true)}>
            Preview
          </Button>
        ))}

      {withReason ? (
        <div className="flex flex-col gap-2">
          <label htmlFor={`reason-${item.id}`} className="text-xs text-ink-muted">Reason</label>
          <Textarea
            id={`reason-${item.id}`}
            maxLength={500}
            value={reason}
            onChange={(event) => setReason(event.target.value)}
          />
          <div className="flex gap-2">
            <Button
              size="sm"
              variant="destructive"
              disabled={reason.trim() === ""}
              onClick={() => onDecide(item.id, withReason, reason.trim())}
            >
              {withReason === "reject" ? "Confirm reject" : "Confirm takedown"}
            </Button>
            <Button size="sm" variant="ghost" onClick={() => setWithReason(null)}>Cancel</Button>
          </div>
        </div>
      ) : (
        <div className="flex gap-2">
          {status !== "approved" && (
            <Button
              size="sm"
              disabled={item.status !== "ready"}
              onClick={() => onDecide(item.id, "approve")}
            >
              Approve
            </Button>
          )}
          {status === "pending_review" && (
            <Button size="sm" variant="outline" onClick={() => setWithReason("reject")}>Reject</Button>
          )}
          {status === "approved" && (
            <Button size="sm" variant="outline" onClick={() => setWithReason("takedown")}>Take down</Button>
          )}
        </div>
      )}
    </li>
  );
}
