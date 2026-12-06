import type {
  AlertRule,
  AlertRuleInput,
  ApiToken,
  Channel,
  ChannelInput,
  EventsResponse,
  Me,
  MetaInfo,
  SamplesResponse,
  Settings,
  TestResult,
  Ups,
} from "./types";

export class ApiError extends Error {
  status: number;
  code: string;

  constructor(status: number, code: string, message: string) {
    super(message);
    this.status = status;
    this.code = code;
  }
}

async function request<T>(path: string, options: RequestInit = {}): Promise<T> {
  const headers = new Headers(options.headers);
  if (options.body && !headers.has("Content-Type")) {
    headers.set("Content-Type", "application/json");
  }
  let res: Response;
  try {
    res = await fetch(path, { ...options, headers, credentials: "same-origin" });
  } catch (err) {
    throw new ApiError(0, "network_error", err instanceof Error ? err.message : "网络请求失败");
  }
  const text = await res.text();
  let data: unknown = null;
  if (text) {
    try {
      data = JSON.parse(text);
    } catch {
      data = text;
    }
  }
  if (!res.ok) {
    if (res.status === 401 && path !== "/api/v1/auth/login") {
      window.dispatchEvent(new Event("upscout:unauthorized"));
    }
    const errObj = (data as { error?: { code?: string; message?: string } } | null)?.error;
    throw new ApiError(res.status, errObj?.code ?? "http_error", errObj?.message ?? `请求失败 (HTTP ${res.status})`);
  }
  return data as T;
}

async function download(path: string, fallbackName: string): Promise<void> {
  let res: Response;
  try {
    res = await fetch(path, { credentials: "same-origin" });
  } catch (err) {
    throw new ApiError(0, "network_error", err instanceof Error ? err.message : "网络请求失败");
  }
  if (!res.ok) {
    if (res.status === 401) {
      window.dispatchEvent(new Event("upscout:unauthorized"));
    }
    let message = `导出失败 (HTTP ${res.status})`;
    try {
      const data = (await res.json()) as { error?: { message?: string } };
      message = data?.error?.message ?? message;
    } catch {
      // 响应不是 JSON 时使用默认提示
    }
    throw new ApiError(res.status, "export_failed", message);
  }
  const disposition = res.headers.get("Content-Disposition") ?? "";
  const match = /filename="?([^";]+)"?/i.exec(disposition);
  const url = URL.createObjectURL(await res.blob());
  const link = document.createElement("a");
  link.href = url;
  link.download = match?.[1] ?? fallbackName;
  document.body.appendChild(link);
  link.click();
  link.remove();
  URL.revokeObjectURL(url);
}

function qs(params: Record<string, string | number | undefined | null>): string {
  const p = new URLSearchParams();
  for (const [k, v] of Object.entries(params)) {
    if (v !== undefined && v !== null && v !== "") p.set(k, String(v));
  }
  const s = p.toString();
  return s ? `?${s}` : "";
}

export interface UpsInput {
  name: string;
  host: string;
  port: number;
  protocol: "apcupsd" | "nut";
  nut_name: string;
  battery_date: string;
  role: "master" | "slave";
  master_host: string;
  enabled: boolean;
}

export const api = {
  login: (username: string, password: string, remember: boolean) =>
    request<{ ok: boolean; username: string; expires_at: number }>("/api/v1/auth/login", {
      method: "POST",
      body: JSON.stringify({ username, password, remember }),
    }),
  logout: () => request<{ ok: boolean }>("/api/v1/auth/logout", { method: "POST" }),
  me: () => request<Me>("/api/v1/auth/me"),
  updateAccount: (body: { username: string; current_password: string; new_password: string }) =>
    request<{ ok: boolean; username: string }>("/api/v1/auth/account", { method: "PUT", body: JSON.stringify(body) }),

  listUps: () => request<{ items: Ups[] }>("/api/v1/ups"),
  createUps: (body: UpsInput) => request<Ups>("/api/v1/ups", { method: "POST", body: JSON.stringify(body) }),
  updateUps: (id: number, body: UpsInput) =>
    request<Ups>(`/api/v1/ups/${id}`, { method: "PUT", body: JSON.stringify(body) }),
  deleteUps: (id: number) => request<{ ok: boolean }>(`/api/v1/ups/${id}`, { method: "DELETE" }),
  linkUps: (id: number, action: "confirm" | "unlink") =>
    request<{ ok: boolean }>(`/api/v1/ups/${id}/link`, { method: "POST", body: JSON.stringify({ action }) }),
  muteUps: (id: number, minutes: number, reason: string) =>
    request<Ups>(`/api/v1/ups/${id}/mute`, { method: "POST", body: JSON.stringify({ minutes, reason }) }),
  unmuteUps: (id: number) => request<Ups>(`/api/v1/ups/${id}/mute`, { method: "DELETE" }),
  samples: (id: number, from: number, to: number, step: string) =>
    request<SamplesResponse>(`/api/v1/ups/${id}/samples${qs({ from, to, step })}`),
  exportSamples: (id: number, from: number, to: number, step: string) =>
    download(`/api/v1/ups/${id}/samples/export${qs({ from, to, step })}`, "upscout-samples.csv"),

  events: (params: { limit?: number; before?: number; level?: string; ups_id?: number }) =>
    request<EventsResponse>(`/api/v1/events${qs(params)}`),
  exportEvents: (params: { from?: number; to?: number; level?: string; ups_id?: number } = {}) =>
    download(`/api/v1/events/export${qs(params)}`, "upscout-events.csv"),

  alerts: (upsId?: number, scope?: string) =>
    request<{ items: AlertRule[] }>(`/api/v1/alerts${qs({ ups_id: upsId, scope })}`),
  createAlert: (body: AlertRuleInput) =>
    request<AlertRule>("/api/v1/alerts", { method: "POST", body: JSON.stringify(body) }),
  updateAlert: (id: number, body: Omit<AlertRuleInput, "ups_id">) =>
    request<AlertRule>(`/api/v1/alerts/${id}`, { method: "PUT", body: JSON.stringify(body) }),
  deleteAlert: (id: number) => request<{ ok: boolean }>(`/api/v1/alerts/${id}`, { method: "DELETE" }),

  channels: () => request<{ items: Channel[]; types: string[] }>("/api/v1/channels"),
  createChannel: (body: ChannelInput) =>
    request<Channel>("/api/v1/channels", { method: "POST", body: JSON.stringify(body) }),
  updateChannel: (id: number, body: Partial<ChannelInput>) =>
    request<Channel>(`/api/v1/channels/${id}`, { method: "PUT", body: JSON.stringify(body) }),
  deleteChannel: (id: number) => request<{ ok: boolean }>(`/api/v1/channels/${id}`, { method: "DELETE" }),
  testChannel: (body: { id: number } | { name?: string; type: string; config: Record<string, unknown> }) =>
    request<TestResult>("/api/v1/channels/test", { method: "POST", body: JSON.stringify(body) }),

  settings: () => request<Settings>("/api/v1/settings"),
  updateSettings: (patch: Partial<Settings>) =>
    request<Settings>("/api/v1/settings", { method: "PUT", body: JSON.stringify(patch) }),

  tokens: () => request<{ items: ApiToken[] }>("/api/v1/tokens"),
  createToken: (name: string) =>
    request<{ id: number; name: string; token: string; created_at: number }>("/api/v1/tokens", {
      method: "POST",
      body: JSON.stringify({ name }),
    }),
  deleteToken: (id: number) => request<{ ok: boolean }>(`/api/v1/tokens/${id}`, { method: "DELETE" }),

  meta: () => request<MetaInfo>("/api/v1/meta"),
};
