import type { Metadata } from "next";

import { ReadView } from "./read-view";

// The catalog needs the access token, which only exists in the browser.
export const metadata: Metadata = { title: "Read" };

export default async function ReadPage({
  params,
}: {
  params: Promise<{ id: string }>;
}) {
  const { id } = await params;
  return <ReadView id={Number(id)} />;
}
