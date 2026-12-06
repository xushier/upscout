import { useMemo, useState } from "react";
import { useSearchParams } from "react-router-dom";
import { useInfiniteQuery, useQuery } from "@tanstack/react-query";
import { BellOff, Download, Loader2, RefreshCw } from "lucide-react";
import { toast } from "sonner";
import { api, ApiError } from "@/lib/api";
import type { EventItem as EventItemType } from "@/lib/types";
import { cn } from "@/lib/utils";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { EventItem } from "@/components/event-item";
import { EmptyState } from "@/components/empty-state";

export default function EventsPage() {
  const [params, setParams] = useSearchParams();
  const level = params.get("level") ?? "all";
  const upsId = params.get("ups") ?? "all";
  const [exporting, setExporting] = useState(false);

  const upsQuery = useQuery({
    queryKey: ["ups"],
    queryFn: api.listUps,
    staleTime: 30_000,
  });

  const query = useInfiniteQuery({
    queryKey: ["events", level, upsId],
    queryFn: ({ pageParam }) =>
      api.events({
        limit: 30,
        before: pageParam || undefined,
        level: level === "all" ? undefined : level,
        ups_id: upsId === "all" ? undefined : Number(upsId),
      }),
    initialPageParam: 0,
    getNextPageParam: (last) =>
      last.has_more && last.items.length > 0 ? last.items[last.items.length - 1].id : undefined,
    refetchInterval: 15_000,
  });

  const items = useMemo(() => {
    const seen = new Set<number>();
    const out: EventItemType[] = [];
    for (const page of query.data?.pages ?? []) {
      for (const event of page.items) {
        if (!seen.has(event.id)) {
          seen.add(event.id);
          out.push(event);
        }
      }
    }
    return out;
  }, [query.data]);

  function updateParam(key: string, value: string) {
    const next = new URLSearchParams(params);
    if (value === "all") next.delete(key);
    else next.set(key, value);
    setParams(next, { replace: true });
  }

  async function handleExport() {
    setExporting(true);
    try {
      await api.exportEvents({
        level: level === "all" ? undefined : level,
        ups_id: upsId === "all" ? undefined : Number(upsId),
      });
      toast.success("事件已导出");
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : "导出失败");
    } finally {
      setExporting(false);
    }
  }

  const upsItems = upsQuery.data?.items ?? [];

  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <h1 className="text-xl font-bold tracking-tight md:text-2xl">事件中心</h1>
          <p className="mt-1 text-xs text-muted-foreground md:text-sm">
            断电、恢复、低电量、通信异常与设备变更记录
          </p>
        </div>
        <div className="flex items-center gap-2">
          <Button variant="outline" size="sm" onClick={handleExport} disabled={exporting}>
            {exporting ? <Loader2 className="animate-spin" /> : <Download />}
            <span className="hidden sm:inline">导出 CSV</span>
          </Button>
          <Button
            variant="outline"
            size="sm"
            onClick={() => query.refetch()}
            disabled={query.isFetching}
          >
            <RefreshCw className={cn(query.isFetching && "animate-spin")} />
            <span className="hidden sm:inline">刷新</span>
          </Button>
        </div>
      </div>

      <div className="flex flex-wrap items-center gap-2">
        <Select value={level} onValueChange={(v) => updateParam("level", v)}>
          <SelectTrigger className="h-9 w-[130px]">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="all">全部级别</SelectItem>
            <SelectItem value="info">信息</SelectItem>
            <SelectItem value="warning">警告</SelectItem>
            <SelectItem value="critical">严重</SelectItem>
          </SelectContent>
        </Select>

        <Select value={upsId} onValueChange={(v) => updateParam("ups", v)}>
          <SelectTrigger className="h-9 w-[170px]">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="all">全部 UPS</SelectItem>
            {upsItems.map((u) => (
              <SelectItem key={u.id} value={String(u.id)}>
                {u.name}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>

        {items.length > 0 ? (
          <span className="text-xs text-muted-foreground">已加载 {items.length} 条</span>
        ) : null}
      </div>

      {query.isError ? (
        <EmptyState
          icon={BellOff}
          title="读取事件失败"
          description={query.error instanceof ApiError ? query.error.message : "请稍后重试"}
          action={
            <Button variant="outline" size="sm" onClick={() => query.refetch()}>
              重试
            </Button>
          }
        />
      ) : query.isLoading ? (
        <Card>
          <CardContent className="space-y-4 p-4">
            {[0, 1, 2, 3].map((i) => (
              <div key={i} className="h-16 animate-pulse rounded-lg bg-muted" />
            ))}
          </CardContent>
        </Card>
      ) : items.length === 0 ? (
        <EmptyState
          icon={BellOff}
          title="暂无事件"
          description="当 UPS 发生断电、恢复、低电量或通信异常时，事件会自动记录在这里。"
        />
      ) : (
        <Card>
          <CardContent className="p-2">
            <div className="divide-y">
              {items.map((event) => (
                <div key={event.id} className="px-2 py-1">
                  <EventItem event={event} />
                </div>
              ))}
            </div>
            <div className="flex justify-center py-3">
              {query.hasNextPage ? (
                <Button
                  variant="outline"
                  size="sm"
                  onClick={() => query.fetchNextPage()}
                  disabled={query.isFetchingNextPage}
                >
                  {query.isFetchingNextPage ? <Loader2 className="animate-spin" /> : null}
                  {query.isFetchingNextPage ? "加载中…" : "加载更多"}
                </Button>
              ) : (
                <span className="text-xs text-muted-foreground">没有更多事件了</span>
              )}
            </div>
          </CardContent>
        </Card>
      )}
    </div>
  );
}
