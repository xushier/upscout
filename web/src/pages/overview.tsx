import { useMemo, useState } from "react";
import { useNavigate } from "react-router-dom";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  AlertTriangle,
  Link2,
  MoreHorizontal,
  Pencil,
  Plus,
  PlugZap,
  RefreshCw,
  Search,
  SearchX,
  Trash2,
  type LucideIcon,
} from "lucide-react";
import { toast } from "sonner";
import { api, ApiError } from "@/lib/api";
import type { Ups } from "@/lib/types";
import { relativeTime } from "@/lib/format";
import { buildMetrics, useMetricSelection } from "@/lib/metrics";
import { cn } from "@/lib/utils";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader } from "@/components/ui/card";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Input } from "@/components/ui/input";
import { StatusBadge } from "@/components/status-badge";
import { MiniChart } from "@/components/mini-chart";
import { EmptyState } from "@/components/empty-state";
import { ConfirmDialog } from "@/components/confirm-dialog";
import { UpsFormDialog } from "@/components/ups-form-dialog";

function Metric({
  icon: Icon,
  label,
  value,
  unit,
}: {
  icon: LucideIcon;
  label: string;
  value: string;
  unit?: string;
}) {
  return (
    <div className="rounded-lg bg-muted/50 px-2 py-1.5">
      <div className="flex items-center gap-1 text-[10px] text-muted-foreground">
        <Icon className="size-3" />
        {label}
      </div>
      <div className="mt-0.5 truncate text-sm font-semibold tabular-nums">
        {value}
        {unit ? <span className="ml-0.5 text-[10px] font-normal text-muted-foreground">{unit}</span> : null}
      </div>
    </div>
  );
}

function UpsMetrics({ ups }: { ups: Ups }) {
  const { keys } = useMetricSelection(ups.id);
  const metrics = buildMetrics(ups);
  const visible = (
    keys === null ? metrics : metrics.filter((metric) => keys.includes(metric.key))
  ).slice(0, 6);

  if (visible.length === 0) {
    return (
      <div className="flex h-[52px] items-center justify-center rounded-lg bg-muted/40 text-[11px] text-muted-foreground">
        {metrics.length > 0 ? "已隐藏指标" : "暂无实时指标"}
      </div>
    );
  }

  return (
    <div className="grid grid-cols-3 gap-2">
      {visible.map((metric) => (
        <Metric
          key={metric.key}
          icon={metric.icon}
          label={metric.label}
          value={metric.value}
          unit={metric.unit}
        />
      ))}
    </div>
  );
}

export default function OverviewPage() {
  const navigate = useNavigate();
  const qc = useQueryClient();
  const [formOpen, setFormOpen] = useState(false);
  const [editing, setEditing] = useState<Ups | null>(null);
  const [deleting, setDeleting] = useState<Ups | null>(null);
  const [query, setQuery] = useState("");
  const [statusFilter, setStatusFilter] = useState("all");
  const [sortBy, setSortBy] = useState("default");

  const upsQuery = useQuery({
    queryKey: ["ups"],
    queryFn: api.listUps,
    refetchInterval: 5_000,
  });

  const deleteMutation = useMutation({
    mutationFn: (id: number) => api.deleteUps(id),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["ups"] });
      toast.success("UPS 已删除");
      setDeleting(null);
    },
    onError: (err) => toast.error(err instanceof ApiError ? err.message : "删除失败"),
  });

  const linkMutation = useMutation({
    mutationFn: (id: number) => api.linkUps(id, "confirm"),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["ups"] });
      toast.success("已确认主从关联");
    },
    onError: (err) => toast.error(err instanceof ApiError ? err.message : "操作失败"),
  });

  const items = upsQuery.data?.items ?? [];
  const counts = useMemo(() => {
    let online = 0;
    let battery = 0;
    let abnormal = 0;
    for (const u of items) {
      if (u.status === "ONLINE") online += 1;
      else if (u.status === "ONBATT") battery += 1;
      else if (u.status === "LOWBATT" || u.status === "COMM_LOST") abnormal += 1;
    }
    return { online, battery, abnormal };
  }, [items]);

  const filtered = useMemo(() => {
    const keyword = query.trim().toLowerCase();
    const result = items.filter((u) => {
      if (statusFilter === "online" && u.status !== "ONLINE") return false;
      if (statusFilter === "onbatt" && u.status !== "ONBATT") return false;
      if (
        statusFilter === "abnormal" &&
        u.status !== "LOWBATT" &&
        u.status !== "COMM_LOST" &&
        u.status !== "UNKNOWN"
      ) {
        return false;
      }
      if (statusFilter === "disabled" && u.enabled) return false;
      if (!keyword) return true;
      return [u.name, u.host, u.hostname, u.model, u.serialno].some((value) =>
        (value ?? "").toLowerCase().includes(keyword),
      );
    });
    if (sortBy === "name") {
      result.sort((a, b) => a.name.localeCompare(b.name, "zh-CN"));
    } else if (sortBy === "status") {
      const rank: Record<string, number> = { LOWBATT: 0, COMM_LOST: 1, ONBATT: 2, UNKNOWN: 3, ONLINE: 4 };
      result.sort((a, b) => {
        const diff = (rank[a.status] ?? 9) - (rank[b.status] ?? 9);
        return diff !== 0 ? diff : b.updated_at - a.updated_at;
      });
    } else if (sortBy === "updated") {
      result.sort((a, b) => b.updated_at - a.updated_at);
    }
    return result;
  }, [items, query, statusFilter, sortBy]);

  function openCreate() {
    setEditing(null);
    setFormOpen(true);
  }

  function openEdit(ups: Ups) {
    setEditing(ups);
    setFormOpen(true);
  }

  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <h1 className="text-xl font-bold tracking-tight md:text-2xl">总览</h1>
          <p className="mt-1 text-xs text-muted-foreground md:text-sm">
            {items.length === 0
              ? "添加 UPS 后开始实时监控"
              : `共 ${items.length} 个节点 · 在线 ${counts.online} · 电池供电 ${counts.battery} · 异常 ${counts.abnormal}`}
          </p>
        </div>
        <div className="flex items-center gap-2">
          <Button
            variant="outline"
            size="sm"
            onClick={() => upsQuery.refetch()}
            disabled={upsQuery.isFetching}
            title="刷新"
          >
            <RefreshCw className={cn(upsQuery.isFetching && "animate-spin")} />
            <span className="hidden sm:inline">刷新</span>
          </Button>
          <Button size="sm" onClick={openCreate}>
            <Plus />
            添加 UPS
          </Button>
        </div>
      </div>

      {upsQuery.isError ? (
        <EmptyState
          icon={AlertTriangle}
          title="读取 UPS 列表失败"
          description={upsQuery.error instanceof ApiError ? upsQuery.error.message : "请检查网络或稍后重试"}
          action={
            <Button variant="outline" size="sm" onClick={() => upsQuery.refetch()}>
              重试
            </Button>
          }
        />
      ) : upsQuery.isLoading ? (
        <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-3">
          {[0, 1, 2].map((i) => (
            <div key={i} className="h-[260px] animate-pulse rounded-xl border bg-card" />
          ))}
        </div>
      ) : items.length === 0 ? (
        <EmptyState
          icon={PlugZap}
          title="还没有添加 UPS"
          description="填写 apcupsd 所在机器的地址，UPScout 会通过 NIS 协议（3551）只读采集 UPS 状态。"
          action={
            <Button size="sm" onClick={openCreate}>
              <Plus />
              添加第一个 UPS
            </Button>
          }
        />
      ) : (
        <div className="space-y-4">
          <div className="flex flex-wrap items-center gap-2">
            <div className="relative w-full sm:w-[260px]">
              <Search className="pointer-events-none absolute left-2.5 top-1/2 size-4 -translate-y-1/2 text-muted-foreground" />
              <Input
                value={query}
                onChange={(e) => setQuery(e.target.value)}
                placeholder="搜索名称、地址、型号或序列号"
                aria-label="搜索 UPS"
                className="h-9 pl-8"
              />
            </div>
            <Select value={statusFilter} onValueChange={setStatusFilter}>
              <SelectTrigger className="h-9 w-[130px]">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="all">全部状态</SelectItem>
                <SelectItem value="online">在线</SelectItem>
                <SelectItem value="onbatt">电池供电</SelectItem>
                <SelectItem value="abnormal">异常/未知</SelectItem>
                <SelectItem value="disabled">已停用</SelectItem>
              </SelectContent>
            </Select>
            <Select value={sortBy} onValueChange={setSortBy}>
              <SelectTrigger className="h-9 w-[130px]">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="default">默认顺序</SelectItem>
                <SelectItem value="updated">最近更新</SelectItem>
                <SelectItem value="name">名称</SelectItem>
                <SelectItem value="status">状态优先</SelectItem>
              </SelectContent>
            </Select>
            {query.trim() || statusFilter !== "all" ? (
              <span className="text-xs text-muted-foreground">
                显示 {filtered.length} / {items.length} 个节点
              </span>
            ) : null}
          </div>

          {filtered.length === 0 ? (
            <EmptyState
              icon={SearchX}
              title="没有匹配的 UPS"
              description="尝试调整搜索关键词或状态筛选条件"
              action={
                <Button
                  variant="outline"
                  size="sm"
                  onClick={() => {
                    setQuery("");
                    setStatusFilter("all");
                  }}
                >
                  清除筛选
                </Button>
              }
            />
          ) : (
            <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-3">
              {filtered.map((u) => (
            <div
              key={u.id}
              role="link"
              tabIndex={0}
              onClick={() => navigate(`/ups/${u.id}`)}
              onKeyDown={(e) => {
                if (e.key === "Enter" || e.key === " ") navigate(`/ups/${u.id}`);
              }}
              className="cursor-pointer outline-none"
            >
              <Card className="h-full transition-all hover:border-primary/40 hover:shadow-md focus-visible:ring-2 focus-visible:ring-ring/40">
                <CardHeader className="gap-2 p-4 pb-2">
                  <div className="flex items-start justify-between gap-2">
                    <div className="min-w-0">
                      <div className="flex flex-wrap items-center gap-1.5">
                        <h3 className="truncate text-[15px] font-semibold">{u.name}</h3>
                        {u.role === "slave" ? (
                          <Badge variant="outline" className="px-1.5 text-[10px]">
                            从节点
                          </Badge>
                        ) : null}
                        {!u.enabled ? (
                          <Badge variant="muted" className="px-1.5 text-[10px]">
                            已停用
                          </Badge>
                        ) : null}
                        {u.muted_until > Date.now() / 1000 ? (
                          <Badge variant="warning" className="px-1.5 text-[10px]">
                            静默中
                          </Badge>
                        ) : null}
                      </div>
                      <p className="mt-0.5 truncate text-xs text-muted-foreground">
                        {u.host}:{u.port}
                        {u.hostname ? ` · ${u.hostname}` : ""}
                      </p>
                    </div>
                    <div className="flex shrink-0 items-center gap-1">
                      <StatusBadge status={u.status} />
                      <DropdownMenu>
                        <DropdownMenuTrigger asChild>
                          <Button
                            variant="ghost"
                            size="icon-sm"
                            aria-label="更多操作"
                            onClick={(e) => e.stopPropagation()}
                          >
                            <MoreHorizontal />
                          </Button>
                        </DropdownMenuTrigger>
                        <DropdownMenuContent align="end" onClick={(e) => e.stopPropagation()}>
                          <DropdownMenuItem
                            onClick={(e) => {
                              e.stopPropagation();
                              openEdit(u);
                            }}
                          >
                            <Pencil />
                            编辑
                          </DropdownMenuItem>
                          {u.parent_id != null && u.link_state !== "confirmed" ? (
                            <DropdownMenuItem
                              onClick={(e) => {
                                e.stopPropagation();
                                linkMutation.mutate(u.id);
                              }}
                            >
                              <Link2 />
                              确认主从关联
                            </DropdownMenuItem>
                          ) : null}
                          <DropdownMenuSeparator />
                          <DropdownMenuItem
                            className="text-destructive focus:text-destructive"
                            onClick={(e) => {
                              e.stopPropagation();
                              setDeleting(u);
                            }}
                          >
                            <Trash2 />
                            删除
                          </DropdownMenuItem>
                        </DropdownMenuContent>
                      </DropdownMenu>
                    </div>
                  </div>
                </CardHeader>
                <CardContent className="space-y-3 p-4 pt-1">
                  <UpsMetrics ups={u} />
                  <MiniChart upsId={u.id} />
                  <div className="flex items-center justify-between gap-2 text-[11px] text-muted-foreground">
                    <span>更新于 {relativeTime(u.updated_at)}</span>
                    {u.link_hint ? (
                      <span className="truncate text-warning">{u.link_hint}</span>
                    ) : u.children.length > 0 ? (
                      <span className="shrink-0">{u.children.length} 个从节点</span>
                    ) : u.last_error ? (
                      <span className="truncate text-destructive">{u.last_error}</span>
                    ) : null}
                  </div>
                </CardContent>
              </Card>
            </div>
              ))}
            </div>
          )}
        </div>
      )}

      <UpsFormDialog open={formOpen} onOpenChange={setFormOpen} ups={editing} />

      <ConfirmDialog
        open={deleting !== null}
        onOpenChange={(open) => {
          if (!open) setDeleting(null);
        }}
        title={`删除「${deleting?.name ?? ""}」？`}
        description="删除后将停止采集，并移除相关的历史采样与事件记录，该操作不可恢复。"
        confirmText="删除"
        destructive
        loading={deleteMutation.isPending}
        onConfirm={() => {
          if (deleting) deleteMutation.mutate(deleting.id);
        }}
      />
    </div>
  );
}
