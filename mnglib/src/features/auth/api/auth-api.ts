import { userApi, type User } from "@entities/user";

import {
  ApiError,
  http,
  isMockMode,
  mockDelay,
  tokenStorage,
} from "@shared/api";

export type LoginResponse = {
  accessToken: string;
  user: User;
};

export type RegisterResponse = {
  user: User;
};

export type AuthErrorCode =
  | "email_taken"
  | "username_taken"
  | "validation_failed"
  | "invalid_body"
  | "internal";

export type AuthApiError = ApiError & { code?: AuthErrorCode };

type ApiErrorResponse = {
  error?: {
    code?: string;
    message?: string;
  };
};

export const authApi = {
  async register(
    email: string,
    username: string,
    password: string
  ): Promise<User> {
    if (isMockMode()) {
      await mockDelay();
      const user = await userApi.getProfile();
      return { ...user, email, username, handle: username.toLowerCase() };
    }

    try {
      const response = await http.post<RegisterResponse>("/auth/register", {
        body: { email, username, password },
      });

      return response.user;
    } catch (error) {
      if (error instanceof ApiError) {
        let code: AuthErrorCode = "internal";
        let message = "Registration failed. Please try again.";

        const payload = error.payload as ApiErrorResponse | undefined;
        code = (payload?.error?.code as AuthErrorCode | undefined) ?? code;
        message =
          payload?.error?.message ??
          getRegistrationStatusError(error.status) ??
          message;

        throw Object.assign(error, { code, message });
      }

      throw error;
    }
  },

  async login(email: string, password: string): Promise<LoginResponse> {
    if (isMockMode()) {
      await mockDelay();
      const user = await userApi.getProfile();
      const response: LoginResponse = { accessToken: "mock-session-token", user };
      tokenStorage.set(response.accessToken);
      return response;
    }

    const response = await http.post<LoginResponse>("/auth/browser/login", {
      body: { email, password },
    });
    tokenStorage.set(response.accessToken);
    return response;
  },

  /** Asks the server: the access token is in memory and is gone after a reload. */
  async hasSession(): Promise<boolean> {
    if (isMockMode()) return tokenStorage.get() !== null;
    try {
      await http.get("/me/profile");
      return true;
    } catch (error) {
      if (error instanceof ApiError && error.status === 401) return false;
      throw error;
    }
  },

  async logout(): Promise<void> {
    if (!isMockMode()) {
      await http.post<void>("/auth/browser/logout");
    }
    tokenStorage.clear();
  },
};

function getRegistrationStatusError(status: number): string | null {
  switch (status) {
    case 409:
      return "Email or username is already registered.";
    case 422:
      return "Email, username and a password with at least 8 characters are required.";
    default:
      return null;
  }
}
