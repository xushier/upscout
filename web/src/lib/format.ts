import type { Level, UpsStatus } from "./types";

export function formatDateTime(unix?: number | null): string {
  if (!unix) return "—";
  const d = new Date(unix * 1000);
  const pad = (n: number) => String(n).padStart(2, "0");
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}`;
}

export function formatDate(unix?: number | null): string {
  if (!unix) return "—";
  const d = new Date(unix * 1000);
  const pad = (n: number) => String(n).padStart(2, "0");
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
}

export function formatClock(unix: number, spanSeconds: number): string {
  const d = new Date(unix * 1000);
  const pad = (n: number) => String(n).padStart(2, "0");
  if (spanSeconds > 3 * 86400) {
    return `${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
  }
  if (spanSeconds > 86400) {
    return `${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`;
  }
  return `${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

export function relativeTime(unix?: number | null): string {
  if (!unix) return "从未";
  const diff = Math.floor(Date.now() / 1000) - unix;
  if (diff < 0) return "刚刚";
  if (diff < 60) return "刚刚";
  if (diff < 3600) return `${Math.floor(diff / 60)} 分钟前`;
  if (diff < 86400) return `${Math.floor(diff / 3600)} 小时前`;
  if (diff < 7 * 86400) return `${Math.floor(diff / 86400)} 天前`;
  return formatDate(unix);
}

export function formatVersion(version?: string | null): string {
  const text = (version ?? "").trim();
  if (!text) return "—";
  const clean = text.replace(/^v(?=\d)/i, "");
  if (clean === "dev" || clean === "unknown") return clean;
  return `v${clean}`;
}

export function num(v: number | null | undefined, digits = 1): string {
  if (v === null || v === undefined || Number.isNaN(v)) return "—";
  return v.toFixed(digits);
}

export function pct(v: number | null | undefined): string {
  if (v === null || v === undefined || Number.isNaN(v)) return "—";
  return `${Math.round(v)}%`;
}

export function minutes(v: number | null | undefined): string {
  if (v === null || v === undefined || Number.isNaN(v)) return "—";
  if (v >= 60) {
    const h = Math.floor(v / 60);
    const m = Math.round(v % 60);
    return `${h} 时 ${m} 分`;
  }
  return `${Math.round(v)} 分钟`;
}

export function minutesShort(v: number | null | undefined): string {
  if (v === null || v === undefined || Number.isNaN(v)) return "—";
  if (v >= 60) return `${(v / 60).toFixed(1)} 时`;
  return `${Math.round(v)} 分`;
}

export const statusMeta: Record<UpsStatus, { label: string; dot: string; badge: string }> = {
  ONLINE: { label: "在线", dot: "bg-success", badge: "bg-success/12 text-success border-success/25" },
  ONBATT: { label: "电池供电", dot: "bg-warning", badge: "bg-warning/12 text-warning border-warning/25" },
  LOWBATT: { label: "低电量", dot: "bg-destructive", badge: "bg-destructive/12 text-destructive border-destructive/25" },
  COMM_LOST: { label: "通信中断", dot: "bg-destructive", badge: "bg-destructive/12 text-destructive border-destructive/25" },
  UNKNOWN: { label: "未知", dot: "bg-muted-foreground", badge: "bg-muted text-muted-foreground border-border" },
};

export const levelMeta: Record<Level, { label: string; badge: string }> = {
  critical: { label: "严重", badge: "bg-destructive/12 text-destructive border-destructive/25" },
  warning: { label: "警告", badge: "bg-warning/12 text-warning border-warning/25" },
  info: { label: "信息", badge: "bg-primary/10 text-primary border-primary/20" },
};

export const linkStateMeta: Record<string, { label: string; badge: string }> = {
  inferred: { label: "推断", badge: "bg-muted text-muted-foreground border-border" },
  inferred_serial: { label: "序列号一致", badge: "bg-primary/10 text-primary border-primary/20" },
  confirmed: { label: "已确认", badge: "bg-success/12 text-success border-success/25" },
  conflict: { label: "关联存疑", badge: "bg-warning/12 text-warning border-warning/25" },
  unmatched: { label: "未匹配", badge: "bg-destructive/12 text-destructive border-destructive/25" },
};

export const eventTypeTitles: Record<string, string> = {
  "ups.power.out": "UPS 断电",
  "ups.power.back": "UPS 供电恢复",
  "ups.lowbattery": "UPS 电量不足",
  "ups.battery.recovered": "UPS 电池电量恢复",
  "ups.comm.lost": "UPS 通信中断",
  "ups.comm.back": "UPS 通信恢复",
  "ups.serial.changed": "UPS 序列号变更",
  "ups.battery.health": "电池健康提醒",
  "alert.rule": "自定义告警触发",
  "alert.rule.clear": "自定义告警恢复",
  "system.started": "UPScout 已启动",
  "system.digest": "每日巡检摘要",
};

export function eventTitle(type: string, fallback?: string): string {
  return eventTypeTitles[type] ?? fallback ?? type;
}
