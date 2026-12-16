import type { Metadata } from "next";

import { LoginContainer } from "@features/auth";

export const metadata: Metadata = {
  title: "Login",
};

export default async function LoginPage({
  searchParams,
}: {
  searchParams: Promise<{ registered?: string }>;
}) {
  const { registered } = await searchParams;
  return <LoginContainer registered={registered === "1"} />;
}
