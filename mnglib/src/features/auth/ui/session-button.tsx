"use client";

import Link from "next/link";
import { LogInIcon } from "lucide-react";

import { useAsyncData } from "@/shared/lib/use-async-data";

import { authApi } from "../api/auth-api";
import { LogoutButton } from "./logout-button";

/** Sign out for a user, sign in for a visitor, nothing while unknown. */
function SessionButton() {
  const { data } = useAsyncData(authApi.hasSession);

  if (data === null) return null;
  if (data) return <LogoutButton />;
  return (
    <Link
      href="/login"
      aria-label="Sign in"
      title="Sign in"
      className="flex h-11 w-full items-center justify-center rounded-xl text-brand-light transition-colors duration-200 hover:bg-brand/10"
    >
      <LogInIcon size={18} />
    </Link>
  );
}

export { SessionButton };
