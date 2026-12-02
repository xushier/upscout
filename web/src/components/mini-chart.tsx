import { useQuery } from "@tanstack/react-query";
import { Area, AreaChart, ResponsiveContainer } from "recharts";
import { api } from "@/lib/api";

export function MiniChart({ upsId }: { upsId: number }) {
  const query = useQuery({
    queryKey: ["samples", upsId, "spark"],
    queryFn: () => {
      const to = Math.floor(Date.now() / 1000);
      return api.samples(upsId, to - 1800, to, "raw");
    },
    refetchInterval: 30_000,
  });

  const data = query.data?.items ?? [];
  if (data.length < 2) {
    return (
      <div className="flex h-11 items-center justify-center rounded-md bg-muted/40 text-[10px] text-muted-foreground">
        暂无历史曲线
      </div>
    );
  }

  const gid = `spark-${upsId}`;
  return (
    <div className="h-11 w-full">
      <ResponsiveContainer width="100%" height="100%">
        <AreaChart data={data} margin={{ top: 3, right: 0, bottom: 0, left: 0 }}>
          <defs>
            <linearGradient id={gid} x1="0" y1="0" x2="0" y2="1">
              <stop offset="0%" stopColor="var(--chart-3)" stopOpacity={0.35} />
              <stop offset="100%" stopColor="var(--chart-3)" stopOpacity={0.02} />
            </linearGradient>
          </defs>
          <Area
            type="monotone"
            dataKey="bcharge"
            stroke="var(--chart-3)"
            strokeWidth={1.5}
            fill={`url(#${gid})`}
            dot={false}
            isAnimationActive={false}
            connectNulls={false}
          />
        </AreaChart>
      </ResponsiveContainer>
    </div>
  );
}
