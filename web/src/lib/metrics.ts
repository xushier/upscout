import { useCallback, useEffect, useState } from "react";
import {
  Activity,
  AlertTriangle,
  ArrowLeftRight,
  Battery,
  BatteryCharging,
  BatteryMedium,
  Bell,
  CircleDot,
  Clock,
  Cpu,
  Factory,
  Gauge,
  PlugZap,
  Power,
  Repeat,
  ShieldCheck,
  SlidersHorizontal,
  Thermometer,
  Timer,
  Zap,
  type LucideIcon,
} from "lucide-react";
import { minutesShort } from "./format";
import type { Ups } from "./types";

type MetricKind = "number" | "percent" | "minutes" | "seconds" | "text";

interface MetricDef {
  label: string;
  icon: LucideIcon;
  order: number;
  kind?: MetricKind;
  unit?: string;
  digits?: number;
}

export interface UpsMetric {
  key: string;
  label: string;
  value: string;
  unit?: string;
  icon: LucideIcon;
}

// 这些字段是设备元数据，作为指标卡片没有意义，改为在“设备信息”中展示。
const META_KEYS = new Set([
  "APC",
  "DATE",
  "END APC",
  "HOSTNAME",
  "VERSION",
  "UPSNAME",
  "CABLE",
  "DRIVER",
  "UPSMODE",
  "STARTTIME",
  "SHARE",
  "MODEL",
  "STATUS",
  "SERIALNO",
  "FIRMWARE",
  "BATTDATE",
  "MFG",
]);

const METRIC_DEFS: Record<string, MetricDef> = {
  LINEV: { label: "输入电压", icon: Zap, kind: "number", unit: "V", digits: 1, order: 10 },
  OUTPUTV: { label: "输出电压", icon: PlugZap, kind: "number", unit: "V", digits: 1, order: 12 },
  LOADPCT: { label: "负载", icon: Gauge, kind: "percent", order: 20 },
  BCHARGE: { label: "电池容量", icon: BatteryCharging, kind: "percent", order: 22 },
  TIMELEFT: { label: "剩余时间", icon: Clock, kind: "minutes", order: 24 },
  BATTV: { label: "电池电压", icon: BatteryMedium, kind: "number", unit: "V", digits: 1, order: 26 },
  ITEMP: { label: "温度", icon: Thermometer, kind: "number", unit: "℃", digits: 1, order: 28 },
  LINEFREQ: { label: "输入频率", icon: Activity, kind: "number", unit: "Hz", digits: 1, order: 30 },
  OUTCURNT: { label: "输出电流", icon: Activity, kind: "number", unit: "A", digits: 1, order: 32 },
  NOMINV: { label: "额定输入电压", icon: Zap, kind: "number", unit: "V", digits: 0, order: 40 },
  NOMBATTV: { label: "额定电池电压", icon: BatteryMedium, kind: "number", unit: "V", digits: 1, order: 42 },
  NOMPOWER: { label: "额定功率", icon: Power, kind: "number", unit: "W", digits: 0, order: 44 },
  MAXLINEV: { label: "最高输入电压", icon: Zap, kind: "number", unit: "V", digits: 1, order: 46 },
  MINLINEV: { label: "最低输入电压", icon: Zap, kind: "number", unit: "V", digits: 1, order: 48 },
  LOTRANS: { label: "低压转换点", icon: ArrowLeftRight, kind: "number", unit: "V", digits: 1, order: 50 },
  HITRANS: { label: "高压转换点", icon: ArrowLeftRight, kind: "number", unit: "V", digits: 1, order: 52 },
  MBATTCHG: { label: "低电量阈值", icon: Battery, kind: "percent", order: 54 },
  MINTIMEL: { label: "最短续航", icon: Timer, kind: "minutes", order: 56 },
  MAXTIME: { label: "最长续航", icon: Timer, kind: "seconds", order: 58 },
  ALARMDEL: { label: "告警延迟", icon: Timer, kind: "seconds", order: 60 },
  DWAKE: { label: "唤醒延迟", icon: Timer, kind: "seconds", order: 62 },
  DSHUTD: { label: "关机延迟", icon: Timer, kind: "seconds", order: 64 },
  WAKEUP: { label: "唤醒时间", icon: Timer, kind: "seconds", order: 66 },
  RETPCT: { label: "回充阈值", icon: BatteryCharging, kind: "percent", order: 68 },
  NUMXFERS: { label: "切换次数", icon: Repeat, kind: "number", unit: "次", digits: 0, order: 70 },
  TONBATT: { label: "本次电池时间", icon: Clock, kind: "seconds", order: 72 },
  CUMONBATT: { label: "累计电池时间", icon: Clock, kind: "seconds", order: 74 },
  XOFFBATT: { label: "电池关闭条件", icon: Power, kind: "text", order: 76 },
  STATFLAG: { label: "状态标志", icon: CircleDot, kind: "text", order: 80 },
  SELFTEST: { label: "自检结果", icon: ShieldCheck, kind: "text", order: 82 },
  LASTSTEST: { label: "最近自检", icon: ShieldCheck, kind: "text", order: 84 },
  LASTXFER: { label: "最近切换原因", icon: Repeat, kind: "text", order: 86 },
  SENSE: { label: "灵敏度", icon: SlidersHorizontal, kind: "text", order: 88 },
  MFG: { label: "厂商", icon: Factory, kind: "text", order: 90 },
  "BATTERY.TYPE": { label: "电池类型", icon: Battery, kind: "text", order: 92 },
  "OUTPUT.FREQUENCY": { label: "输出频率", icon: Activity, kind: "number", unit: "Hz", digits: 1, order: 34 },
  "UPS.POWER": { label: "视在功率", icon: Power, kind: "number", unit: "VA", digits: 0, order: 36 },
  "UPS.REALPOWER": { label: "实际功率", icon: Power, kind: "number", unit: "W", digits: 0, order: 38 },
  "UPS.BEEPER.STATUS": { label: "蜂鸣器", icon: Bell, kind: "text", order: 94 },
  "UPS.FIRMWARE.AUX": { label: "固件扩展", icon: Cpu, kind: "text", order: 96 },
  "UPS.ALARM": { label: "告警信息", icon: AlertTriangle, kind: "text", order: 98 },
  "UPS.LOAD.HIGH": { label: "高负载阈值", icon: Gauge, kind: "percent", order: 100 },
  "INPUT.SENSITIVITY": { label: "灵敏度", icon: SlidersHorizontal, kind: "text", order: 102 },
  "UPS.DELAY.REBOOT": { label: "重启延迟", icon: Timer, kind: "seconds", order: 104 },
  "BATTERY.CHARGE.WARNING": { label: "电池告警阈值", icon: BatteryCharging, kind: "percent", order: 106 },
};

const NUMBER_RE = /^[-+]?(?:\d+\.?\d*|\.\d+)/;
const NUMBER_UNIT_RE = /^([-+]?(?:\d+\.?\d*|\.\d+))\s*(.*)$/;

export function isBlankValue(value: string | null | undefined): boolean {
  const text = (value ?? "").trim();
  if (text === "") return true;
  return /^(?:n\/a|blank|-|none)$/i.test(text);
}

function numberPrefix(text: string): number | null {
  const m = text.match(NUMBER_RE);
  if (!m) return null;
  const n = Number(m[0]);
  return Number.isFinite(n) ? n : null;
}

function formatSeconds(n: number): { value: string; unit: string } {
  if (n >= 3600) return { value: (n / 3600).toFixed(1), unit: "h" };
  if (n >= 60) return { value: (n / 60).toFixed(1), unit: "min" };
  return { value: String(Math.round(n)), unit: "s" };
}

function formatMetric(def: MetricDef | undefined, text: string): { value: string; unit?: string } {
  if (!def) {
    const m = text.match(NUMBER_UNIT_RE);
    if (m) {
      const unit = m[2].trim();
      // 仅当后缀像单位（纯字母/百分号）时才拆分，避免把 0x05000008 之类的值截断。
      if (!unit) return { value: m[1] };
      if (/^[A-Za-z%℃°][A-Za-z%℃°/ ]*$/.test(unit)) return { value: m[1], unit };
    }
    return { value: text };
  }
  if (def.kind === "text") return { value: text };
  if (def.kind === "percent") {
    const n = numberPrefix(text);
    return n === null ? { value: text } : { value: `${Math.round(n)}%` };
  }
  if (def.kind === "minutes") {
    const n = numberPrefix(text);
    return n === null ? { value: text } : { value: minutesShort(n) };
  }
  if (def.kind === "seconds") {
    const n = numberPrefix(text);
    return n === null ? { value: text } : formatSeconds(n);
  }
  const n = numberPrefix(text);
  if (n === null) return { value: text };
  return { value: n.toFixed(def.digits ?? 1), unit: def.unit };
}

// 从 NIS 原始字段构建设备当前可展示的指标，过滤掉空值与元数据。
export function buildMetrics(ups: Ups): UpsMetric[] {
  const raw = ups.raw ?? {};
  const metrics: UpsMetric[] = [];
  for (const [rawKey, rawValue] of Object.entries(raw)) {
    const displayKey = rawKey.trim();
    const key = displayKey.toUpperCase();
    if (!key || META_KEYS.has(key) || key.startsWith("DRIVER.") || key === "DEVICE.TYPE") continue;
    const text = (rawValue ?? "").trim();
    if (isBlankValue(text)) continue;
    const def = METRIC_DEFS[key];
    const formatted = formatMetric(def, text);
    metrics.push({
      key,
      label: def?.label ?? displayKey,
      icon: def?.icon ?? Activity,
      ...formatted,
    });
  }
  metrics.sort((a, b) => {
    const orderA = METRIC_DEFS[a.key]?.order ?? 200;
    const orderB = METRIC_DEFS[b.key]?.order ?? 200;
    return orderA - orderB || a.key.localeCompare(b.key);
  });
  return metrics;
}

const STORAGE_PREFIX = "upscout.metrics.";
const METRICS_EVENT = "upscout:metrics";

function storageKey(upsId: number): string {
  return `${STORAGE_PREFIX}${upsId}`;
}

function loadMetricSelection(upsId: number): string[] | null {
  try {
    const stored = localStorage.getItem(storageKey(upsId));
    if (!stored) return null;
    const parsed: unknown = JSON.parse(stored);
    if (!Array.isArray(parsed)) return null;
    return parsed.filter((item): item is string => typeof item === "string");
  } catch {
    return null;
  }
}

function saveMetricSelection(upsId: number, keys: string[] | null) {
  try {
    if (keys === null) {
      localStorage.removeItem(storageKey(upsId));
    } else {
      localStorage.setItem(storageKey(upsId), JSON.stringify(keys));
    }
  } catch {
    // 隐私模式或存储已满时忽略，仅本次生效。
  }
  window.dispatchEvent(new CustomEvent<number>(METRICS_EVENT, { detail: upsId }));
}

// keys 为 null 表示默认全选（当前可用指标），[] 表示全部隐藏。
export function useMetricSelection(upsId: number): {
  keys: string[] | null;
  save: (keys: string[] | null) => void;
} {
  const [keys, setKeys] = useState<string[] | null>(() => loadMetricSelection(upsId));

  useEffect(() => {
    setKeys(loadMetricSelection(upsId));
    const onUpdate = (event: Event) => {
      if ((event as CustomEvent<number>).detail !== upsId) return;
      setKeys(loadMetricSelection(upsId));
    };
    window.addEventListener(METRICS_EVENT, onUpdate);
    return () => window.removeEventListener(METRICS_EVENT, onUpdate);
  }, [upsId]);

  const save = useCallback(
    (next: string[] | null) => {
      saveMetricSelection(upsId, next);
    },
    [upsId],
  );

  return { keys, save };
}
