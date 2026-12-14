"use client";

import { useState } from "react";
import { useRouter } from "next/navigation";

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
    <div>
      <button
        type="button"
        disabled={isPending}
        onClick={signOut}
        className="rounded-md border px-3 py-2 text-sm disabled:opacity-50"
      >
        Sign out
      </button>
      {error && <p role="alert">{error}</p>}
    </div>
  );
}

export { LogoutButton };
