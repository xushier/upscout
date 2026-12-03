export type UpsStatus = "ONLINE" | "ONBATT" | "LOWBATT" | "COMM_LOST" | "UNKNOWN";
export type Level = "info" | "warning" | "critical";

export interface UpsChild {
  id: number;
  name: string;
  host: string;
  status: UpsStatus;
  link_state: string;
}

export interface Ups {
  id: number;
  name: string;
  host: string;
  port: number;
  protocol: "apcupsd" | "nut";
  nut_name: string;
  role: "master" | "slave";
  master_host: string;
  enabled: boolean;
  status: UpsStatus;
  online: boolean;
  hostname: string;
  model: string;
  serialno: string;
  firmware: string;
  linev: number | null;
  loadpct: number | null;
  bcharge: number | null;
  timeleft: number | null;
  battv: number | null;
  itemp: number | null;
  raw: Record<string, string> | null;
  comm_failures: number;
  last_error?: string;
  updated_at: number;
  parent_id: number | null;
  link_state: string | null;
  link_hint?: string;
  children: UpsChild[];
}

export interface SamplePoint {
  ts: number;
  status: string;
  linev: number | null;
  loadpct: number | null;
  bcharge: number | null;
  timeleft: number | null;
  battv: number | null;
  itemp: number | null;
}

export interface SamplesResponse {
  step: string;
  items: SamplePoint[];
}

export interface EventItem {
  id: number;
  ups_id: number | null;
  ups_name?: string;
  ups_host?: string;
  type: string;
  level: Level;
  message: string;
  detail?: Record<string, unknown>;
  created_at: number;
  notified: boolean;
}

export interface EventsResponse {
  items: EventItem[];
  has_more: boolean;
}

export type ChannelType = "ntfy" | "gotify" | "webhook" | "wecom_app" | "wecom_bot" | "telegram";

export interface Channel {
  id: number;
  name: string;
  type: ChannelType;
  config: Record<string, unknown>;
  enabled: boolean;
  min_level: Level;
  cooldown: number;
  created_at: number;
}

export interface ChannelInput {
  name: string;
  type: ChannelType;
  config: Record<string, unknown>;
  enabled: boolean;
  min_level: Level;
  cooldown: number;
}

export interface TestResult {
  ok: boolean;
  status?: number;
  latency_ms: number;
  response?: string;
  error?: string;
}

export interface Settings {
  "appearance.mode": "light" | "dark" | "system";
  "appearance.theme": "blue" | "cyan" | "emerald" | "violet" | "orange" | "rose";
  "collect.interval": number;
  "collect.timeout": number;
  "collect.fail_threshold": number;
  "alert.battery_low": number;
  "alert.runtime_low": number;
  "retain.sample_days": number;
  "retain.agg_days": number;
}

export interface ApiToken {
  id: number;
  name: string;
  created_at: number;
  last_used_at: number | null;
}

export interface ChangelogSection {
  type: string;
  items: string[];
}

export interface ChangelogRelease {
  version: string;
  date: string;
  sections: ChangelogSection[];
}

export interface MetaInfo {
  name: string;
  version: string;
  commit: string;
  build_date: string;
  author: string;
  repository: string;
  changelog: ChangelogRelease[];
}

export interface Me {
  username: string;
  kind: "session" | "token";
}
