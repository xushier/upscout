import {
  Activity,
  BatteryCharging,
  BatteryWarning,
  BellOff,
  BellRing,
  ClipboardList,
  Rocket,
  RefreshCcw,
  Wifi,
  WifiOff,
  Zap,
  ZapOff,
  type LucideIcon,
} from "lucide-react";
import type { EventItem as EventItemType, Level } from "@/lib/types";
import { eventTitle, formatDateTime, levelMeta } from "@/lib/format";
import { cn } from "@/lib/utils";

const eventIcons: Record<string, LucideIcon> = {
  "ups.power.out": ZapOff,
  "ups.power.back": Zap,
  "ups.lowbattery": BatteryWarning,
  "ups.battery.recovered": BatteryCharging,
  "ups.comm.lost": WifiOff,
  "ups.comm.back": Wifi,
  "ups.serial.changed": RefreshCcw,
  "ups.battery.health": BatteryWarning,
  "alert.rule": BellRing,
  "alert.rule.clear": BellOff,
  "system.started": Rocket,
  "system.digest": ClipboardList,
};

const levelIconClass: Record<Level, string> = {
  critical: "bg-destructive/10 text-destructive",
  warning: "bg-warning/12 text-warning",
  info: "bg-primary/10 text-primary",
};

export function EventItem({ event, compact = false }: { event: EventItemType; compact?: boolean }) {
  const Icon = eventIcons[event.type] ?? Activity;
  const meta = levelMeta[event.level];
  return (
    <div className={cn("flex gap-3", compact ? "py-2" : "rounded-lg border bg-card p-3")}>
      <div
        className={cn(
          "mt-0.5 flex size-8 shrink-0 items-center justify-center rounded-lg",
          levelIconClass[event.level],
        )}
      >
        <Icon className="size-4" />
      </div>
      <div className="min-w-0 flex-1">
        <div className="flex flex-wrap items-center gap-x-2 gap-y-1">
          <span className="text-sm font-semibold">{eventTitle(event.type, event.message)}</span>
          <span
            className={cn(
              "rounded-full border px-1.5 py-0 text-[10px] font-medium leading-4",
              meta.badge,
            )}
          >
            {meta.label}
          </span>
          {event.ups_name ? (
            <span className="text-[11px] text-muted-foreground">· {event.ups_name}</span>
          ) : null}
        </div>
        <p className="mt-0.5 text-xs leading-relaxed text-muted-foreground">{event.message}</p>
        <div className="mt-1 flex flex-wrap items-center gap-x-3 gap-y-0.5 text-[11px] text-muted-foreground">
          <span className="tabular-nums">{formatDateTime(event.created_at)}</span>
          {event.ups_host ? <span className="font-mono">{event.ups_host}</span> : null}
          {!compact ? (
            <span className={event.notified ? "text-success" : ""}>
              {event.notified ? "已通知" : "未通知"}
            </span>
          ) : null}
        </div>
      </div>
    </div>
  );
}
