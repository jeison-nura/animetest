import Link from "next/link";

import { APP_NAME } from "@/shared/config/site";

export default function AuthLayout({
  children,
}: Readonly<{
  children: React.ReactNode;
}>) {
  return (
    <div className="flex min-h-screen flex-col items-center justify-center gap-6 bg-[radial-gradient(ellipse_at_top,#7c3aed26,transparent_60%)] px-4 py-10">
      <Link href="/home" className="flex items-center gap-3">
        <span
          aria-hidden
          className="flex size-11 items-center justify-center rounded-xl bg-gradient-to-br from-brand to-brand-light font-display text-sm font-black text-white shadow-[0_4px_20px_#7c3aed55]"
        >
          ML
        </span>
        <span className="font-display text-2xl font-black text-white">{APP_NAME}</span>
      </Link>
      <main className="w-full max-w-sm">{children}</main>
      <Link href="/home" className="text-sm text-ink-muted transition-colors hover:text-ink">
        Continue without an account
      </Link>
    </div>
  );
}
