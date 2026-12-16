import type { Metadata } from "next";

import { ModerationQueue } from "@features/moderation";

export const metadata: Metadata = {
  title: "Moderation",
};

export default function ModerationPage() {
  return <ModerationQueue />;
}
