import type { Metadata } from "next";

import { WatchView } from "./watch-view";

// The catalog needs the access token, which only exists in the browser.
export const metadata: Metadata = { title: "Watch" };

export default async function WatchPage({
  params,
}: {
  params: Promise<{ id: string }>;
}) {
  const { id } = await params;
  return <WatchView id={Number(id)} />;
}
