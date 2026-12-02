import {
  Area,
  AreaChart,
  CartesianGrid,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from "recharts";
import type { SamplePoint } from "@/lib/types";
import { formatClock, formatDateTime } from "@/lib/format";
import { Card, CardContent, CardHeader } from "@/components/ui/card";
import { cn } from "@/lib/utils";

interface Series {
  key: keyof SamplePoint;
  name: string;
  color: string;
  axis: "left" | "right";
}

const VOLTAGE_LOAD: Series[] = [
  { key: "linev", name: "输入电压 (V)", color: "var(--chart-1)", axis: "left" },
  { key: "loadpct", name: "负载 (%)", color: "var(--chart-4)", axis: "right" },
];

const BATTERY: Series[] = [
  { key: "bcharge", name: "电池容量 (%)", color: "var(--chart-3)", axis: "left" },
  { key: "timeleft", name: "剩余时间 (min)", color: "var(--chart-2)", axis: "right" },
];

function ChartTooltip({ active, payload, label, series }: any) {
  if (!active || !payload?.length) return null;
  return (
    <div className="rounded-lg border bg-popover px-3 py-2 text-xs shadow-lg">
      <p className="mb-1 font-medium tabular-nums">{formatDateTime(Number(label))}</p>
      {payload.map((item: any) => {
        const s = series.find((x: Series) => x.key === item.dataKey);
        const value = item.value;
        return (
          <p key={String(item.dataKey)} className="flex items-center gap-1.5 text-muted-foreground">
            <span className="size-1.5 rounded-full" style={{ background: s?.color ?? item.stroke }} />
            {s?.name ?? item.name}:
            <span className="font-semibold tabular-nums text-foreground">
              {value === null || value === undefined ? "—" : Number(value).toFixed(1)}
            </span>
          </p>
        );
      })}
    </div>
  );
}

function ChartCard({
  id,
  title,
  series,
  points,
  span,
}: {
  id: string;
  title: string;
  series: Series[];
  points: SamplePoint[];
  span: number;
}) {
  return (
    <Card>
      <CardHeader className="flex-row items-center justify-between gap-3 p-4 pb-2">
        <h3 className="text-sm font-semibold">{title}</h3>
        <div className="flex flex-wrap items-center gap-3">
          {series.map((s) => (
            <span key={s.key} className="flex items-center gap-1.5 text-[11px] text-muted-foreground">
              <span className="size-1.5 rounded-full" style={{ background: s.color }} />
              {s.name}
            </span>
          ))}
        </div>
      </CardHeader>
      <CardContent className="p-2 pt-0">
        <div className="h-[220px] w-full">
          <ResponsiveContainer width="100%" height="100%">
            <AreaChart data={points} margin={{ top: 8, right: 8, left: 0, bottom: 0 }}>
              <defs>
                {series.map((s) => (
                  <linearGradient key={s.key} id={`${id}-${s.key}`} x1="0" y1="0" x2="0" y2="1">
                    <stop offset="0%" stopColor={s.color} stopOpacity={0.28} />
                    <stop offset="100%" stopColor={s.color} stopOpacity={0.02} />
                  </linearGradient>
                ))}
              </defs>
              <CartesianGrid strokeDasharray="3 3" stroke="var(--border)" vertical={false} />
              <XAxis
                dataKey="ts"
                tickFormatter={(v: number) => formatClock(v, span)}
                tick={{ fontSize: 10, fill: "var(--muted-foreground)" }}
                axisLine={false}
                tickLine={false}
                minTickGap={48}
              />
              <YAxis
                yAxisId="left"
                width={40}
                tick={{ fontSize: 10, fill: "var(--muted-foreground)" }}
                axisLine={false}
                tickLine={false}
                domain={["auto", "auto"]}
              />
              {series.some((s) => s.axis === "right") ? (
                <YAxis
                  yAxisId="right"
                  orientation="right"
                  width={40}
                  tick={{ fontSize: 10, fill: "var(--muted-foreground)" }}
                  axisLine={false}
                  tickLine={false}
                  domain={["auto", "auto"]}
                />
              ) : null}
              <Tooltip content={<ChartTooltip series={series} />} />
              {series.map((s) => (
                <Area
                  key={s.key}
                  yAxisId={s.axis}
                  type="monotone"
                  dataKey={s.key}
                  name={s.name}
                  stroke={s.color}
                  strokeWidth={1.8}
                  fill={`url(#${id}-${s.key})`}
                  dot={false}
                  isAnimationActive={false}
                  connectNulls={false}
                />
              ))}
            </AreaChart>
          </ResponsiveContainer>
        </div>
        {points.length === 0 ? (
          <p className="pb-4 text-center text-xs text-muted-foreground">当前区间暂无历史数据</p>
        ) : null}
      </CardContent>
    </Card>
  );
}

export function HistoryCharts({
  points,
  span,
  loading,
}: {
  points: SamplePoint[];
  span: number;
  loading?: boolean;
}) {
  return (
    <div className={cn("grid gap-4", loading && "opacity-60 transition-opacity")}>
      <ChartCard id="voltage-load" title="电压与负载" series={VOLTAGE_LOAD} points={points} span={span} />
      <ChartCard id="battery" title="电池状态" series={BATTERY} points={points} span={span} />
    </div>
  );
}
