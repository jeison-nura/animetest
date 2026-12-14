"use client";

import { useState } from "react";
import { useRouter } from "next/navigation";

import { ApiError } from "@shared/api";

import { authApi } from "../api/auth-api";
import { LoginForm, type LoginFormData } from "./login-form";

function LoginContainer({ registered = false }: { registered?: boolean }) {
  const router = useRouter();
  const [error, setError] = useState<string | null>(null);

  async function handleSubmit(data: LoginFormData) {
    setError(null);

    try {
      await authApi.login(data.email, data.password);
      router.replace("/home");
    } catch (apiError) {
      const status = apiError instanceof ApiError ? apiError.status : 0;
      setError(
        status === 401
          ? "Invalid email or password. Please try again."
          : status === 429
            ? "Too many attempts. Try again in a few minutes."
            : "Sign-in is unavailable right now. Please try again."
      );
    }
  }

  return (
    <LoginForm
      onSubmit={handleSubmit}
      error={error}
      notice={registered ? "Account created. Sign in to continue." : null}
    />
  );
}

export { LoginContainer };
