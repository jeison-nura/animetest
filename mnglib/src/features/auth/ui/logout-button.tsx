"use client";

import { useState } from "react";
import { useRouter } from "next/navigation";
import { LogOutIcon } from "lucide-react";

import { authApi } from "../api/auth-api";

function LogoutButton() {
  const router = useRouter();
  const [isPending, setIsPending] = useState(false);
  const [error, setError] = useState<string | null>(null);

  async function signOut() {
    setIsPending(true);
    setError(null);
    try {
      await authApi.logout();
      router.replace("/login");
    } catch {
      setError("Could not sign out. Please try again.");
      setIsPending(false);
    }
  }

  return (
    <div className="relative w-full px-2">
      <button
        type="button"
        aria-label="Sign out"
        title="Sign out"
        disabled={isPending}
        onClick={signOut}
        className="flex h-11 w-full items-center justify-center rounded-xl text-ink-dim transition-colors duration-200 hover:bg-white/5 hover:text-red-400 disabled:opacity-50"
      >
        <LogOutIcon size={18} />
      </button>
      {error && (
        <p
          role="alert"
          className="absolute bottom-0 left-full z-50 ml-2 w-48 rounded-lg border border-line-strong bg-card p-2 text-xs text-red-400"
        >
          {error}
        </p>
      )}
    </div>
  );
}

export { LogoutButton };
