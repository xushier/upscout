import { createContext, useCallback, useContext, useEffect, useMemo, type ReactNode } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { api, ApiError } from "./api";
import type { Me } from "./types";

interface AuthContextValue {
  user: Me | null;
  loading: boolean;
  login: (username: string, password: string, remember: boolean) => Promise<void>;
  logout: () => Promise<void>;
  refresh: () => Promise<unknown>;
}

const AuthContext = createContext<AuthContextValue | null>(null);

export function AuthProvider({ children }: { children: ReactNode }) {
  const qc = useQueryClient();
  const query = useQuery<Me | null>({
    queryKey: ["auth", "me"],
    queryFn: async () => {
      try {
        return await api.me();
      } catch (err) {
        if (err instanceof ApiError && err.status === 401) return null;
        throw err;
      }
    },
    retry: (count, err) => !(err instanceof ApiError && err.status === 401) && count < 1,
    staleTime: 60_000,
  });

  useEffect(() => {
    const onUnauthorized = () => {
      qc.setQueryData<Me | null>(["auth", "me"], null);
    };
    window.addEventListener("upscout:unauthorized", onUnauthorized);
    return () => window.removeEventListener("upscout:unauthorized", onUnauthorized);
  }, [qc]);

  const login = useCallback(
    async (username: string, password: string, remember: boolean) => {
      const res = await api.login(username, password, remember);
      qc.setQueryData<Me | null>(["auth", "me"], () => ({ username: res.username, kind: "session" }));
      await qc.invalidateQueries({ queryKey: ["settings"] });
    },
    [qc],
  );

  const logout = useCallback(async () => {
    try {
      await api.logout();
    } finally {
      qc.setQueryData<Me | null>(["auth", "me"], null);
      qc.removeQueries({ queryKey: ["ups"] });
      qc.removeQueries({ queryKey: ["samples"] });
      qc.removeQueries({ queryKey: ["events"] });
      qc.removeQueries({ queryKey: ["channels"] });
      qc.removeQueries({ queryKey: ["tokens"] });
      qc.removeQueries({ queryKey: ["settings"] });
    }
  }, [qc]);

  const refresh = useCallback(() => query.refetch(), [query.refetch]);
  const value = useMemo(
    () => ({ user: query.data ?? null, loading: query.isPending, login, logout, refresh }),
    [query.data, query.isPending, login, logout, refresh],
  );

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>;
}

export function useAuth() {
  const ctx = useContext(AuthContext);
  if (!ctx) throw new Error("useAuth 必须在 AuthProvider 内使用");
  return ctx;
}
