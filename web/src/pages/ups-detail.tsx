import { useState } from "react";
import { Link, useNavigate, useParams } from "react-router-dom";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  ArrowLeft,
  BellOff,
  BellRing,
  Download,
  Link2,
  Loader2,
  Pencil,
  Power,
  SearchX,
  SlidersHorizontal,
  Trash2,
  Unlink,
  type LucideIcon,
} from "lucide-react";
import { toast } from "sonner";
import { api, ApiError } from "@/lib/api";
import { formatDateTime, relativeTime, statusMeta } from "@/lib/format";
import { buildMetrics, isBlankValue, useMetricSelection } from "@/lib/metrics";
import { cn } from "@/lib/utils";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { StatusBadge, LinkBadge } from "@/components/status-badge";
import { HistoryCharts } from "@/components/history-charts";
import { EventItem } from "@/components/event-item";
import { EmptyState } from "@/components/empty-state";
import { ConfirmDialog } from "@/components/confirm-dialog";
import { UpsFormDialog } from "@/components/ups-form-dialog";
import { MetricsDialog } from "@/components/metrics-dialog";
import { AlertRulesCard } from "@/components/alert-rules";
import { Dialog, DialogContent, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";

const RANGES = [
  { key: "1h", label: "1 小时", seconds: 3600 },
  { key: "24h", label: "24 小时", seconds: 86400 },
  { key: "7d", label: "7 天", seconds: 7 * 86400 },
  { key: "30d", label: "30 天", seconds: 30 * 86400 },
  { key: "1y", label: "1 年", seconds: 365 * 86400 },
] as const;

const MUTE_OPTIONS = [
  { minutes: 60, label: "1 小时" },
  { minutes: 240, label: "4 小时" },
  { minutes: 1440, label: "24 小时" },
  { minutes: 10080, label: "7 天" },
] as const;

type RangeKey = (typeof RANGES)[number]["key"];

function MetricTile({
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
    <div className="rounded-xl border bg-card p-3">
      <div className="flex items-center gap-1.5 text-[11px] text-muted-foreground">
        <Icon className="size-3.5" />
        {label}
      </div>
      <div className="mt-1 truncate text-lg font-semibold tabular-nums">
        {value}
        {unit ? <span className="ml-1 text-xs font-normal text-muted-foreground">{unit}</span> : null}
      </div>
    </div>
  );
}

function InfoRow({ label, value, mono }: { label: string; value: string; mono?: boolean }) {
  return (
    <div className="min-w-0">
      <div className="text-[11px] text-muted-foreground">{label}</div>
      <div className={cn("mt-0.5 truncate text-sm font-medium", mono && "font-mono")}>{value}</div>
    </div>
  );
}

function Stat({ label, value }: { label: string; value: string }) {
  return (
    <div>
      <div className="text-[11px] text-muted-foreground">{label}</div>
      <div className="mt-0.5 text-sm font-semibold">{value}</div>
    </div>
  );
}

export default function UpsDetailPage() {
  const params = useParams();
  const upsId = Number(params.id);
  const navigate = useNavigate();
  const qc = useQueryClient();
  const [rangeKey, setRangeKey] = useState<RangeKey>("24h");
  const [exporting, setExporting] = useState(false);
  const [editOpen, setEditOpen] = useState(false);
  const [deleteOpen, setDeleteOpen] = useState(false);
  const [metricsOpen, setMetricsOpen] = useState(false);
  const [muteOpen, setMuteOpen] = useState(false);
  const [muteMinutes, setMuteMinutes] = useState<number>(MUTE_OPTIONS[0].minutes);
  const [muteReason, setMuteReason] = useState("");
  const { keys: metricKeys } = useMetricSelection(upsId);

  const upsQuery = useQuery({
    queryKey: ["ups"],
    queryFn: api.listUps,
    refetchInterval: 10_000,
  });

  const ups = upsQuery.data?.items.find((u) => u.id === upsId);
  const range = RANGES.find((r) => r.key === rangeKey) ?? RANGES[1];

  const samplesQuery = useQuery({
    queryKey: ["samples", upsId, rangeKey],
    queryFn: () => {
      const to = Math.floor(Date.now() / 1000);
      return api.samples(upsId, to - range.seconds, to, "auto");
    },
    refetchInterval: 60_000,
    enabled: Number.isFinite(upsId) && upsId > 0,
  });

  async function handleExportSamples() {
    setExporting(true);
    try {
      const to = Math.floor(Date.now() / 1000);
      await api.exportSamples(upsId, to - range.seconds, to, "auto");
      toast.success("历史数据已导出");
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : "导出失败");
    } finally {
      setExporting(false);
    }
  }

  const eventsQuery = useQuery({
    queryKey: ["events", "ups", upsId],
    queryFn: () => api.events({ limit: 8, ups_id: upsId }),
    refetchInterval: 15_000,
    enabled: Number.isFinite(upsId) && upsId > 0,
  });

  const settingsQuery = useQuery({
    queryKey: ["settings"],
    queryFn: api.settings,
    staleTime: 60_000,
  });

  const linkMutation = useMutation({
    mutationFn: (action: "confirm" | "unlink") => api.linkUps(upsId, action),
    onSuccess: (_data, action) => {
      qc.invalidateQueries({ queryKey: ["ups"] });
      toast.success(action === "confirm" ? "已确认主从关联" : "已解除关联");
    },
    onError: (err) => toast.error(err instanceof ApiError ? err.message : "操作失败"),
  });

  const deleteMutation = useMutation({
    mutationFn: () => api.deleteUps(upsId),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["ups"] });
      toast.success("UPS 已删除");
      navigate("/", { replace: true });
    },
    onError: (err) => toast.error(err instanceof ApiError ? err.message : "删除失败"),
  });

  const muteMutation = useMutation({
    mutationFn: () => api.muteUps(upsId, muteMinutes, muteReason.trim()),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["ups"] });
      setMuteOpen(false);
      toast.success("已开启告警静默");
    },
    onError: (err) => toast.error(err instanceof ApiError ? err.message : "静默失败"),
  });

  const unmuteMutation = useMutation({
    mutationFn: () => api.unmuteUps(upsId),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["ups"] });
      toast.success("已取消告警静默");
    },
    onError: (err) => toast.error(err instanceof ApiError ? err.message : "操作失败"),
  });

  if (upsQuery.isSuccess && !ups) {
    return (
      <EmptyState
        icon={SearchX}
        title="未找到该 UPS"
        description="该节点可能已被删除，或链接地址有误。"
        action={
          <Button variant="outline" size="sm" asChild>
            <Link to="/">返回总览</Link>
          </Button>
        }
      />
    );
  }

  if (!ups) {
    return (
      <div className="space-y-4">
        <div className="h-8 w-40 animate-pulse rounded-lg bg-muted" />
        <div className="h-28 animate-pulse rounded-xl border bg-card" />
        <div className="grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-6">
          {[0, 1, 2, 3, 4, 5].map((i) => (
            <div key={i} className="h-20 animate-pulse rounded-xl border bg-card" />
          ))}
        </div>
      </div>
    );
  }

  const parent = ups.parent_id != null ? upsQuery.data?.items.find((u) => u.id === ups.parent_id) : undefined;
  const muted = ups.muted_until > Math.floor(Date.now() / 1000);
  const statusBg =
    ups.status === "ONLINE"
      ? "bg-success/10 text-success"
      : ups.status === "ONBATT"
        ? "bg-warning/12 text-warning"
        : ups.status === "LOWBATT" || ups.status === "COMM_LOST"
          ? "bg-destructive/10 text-destructive"
          : "bg-muted text-muted-foreground";
  const events = eventsQuery.data?.items ?? [];
  const points = samplesQuery.data?.items ?? [];
  const batteryAgeLimit = settingsQuery.data?.["alert.battery_age_months"] ?? 36;
  const batteryOld = ups.battery_age_months >= 0 && ups.battery_age_months >= batteryAgeLimit;
  const metrics = buildMetrics(ups);
  const visibleMetrics =
    metricKeys === null ? metrics : metrics.filter((metric) => metricKeys.includes(metric.key));
  const raw = ups.raw ?? {};
  const extraInfo = [
    { label: "厂商", key: "MFG", mono: false },
    { label: "驱动", key: "DRIVER", mono: true },
    { label: "连接线", key: "CABLE", mono: true },
    { label: "工作模式", key: "UPSMODE", mono: false },
    { label: "管理软件", key: "VERSION", mono: true },
    { label: "共享模式", key: "SHARE", mono: false },
    { label: "启动时间", key: "STARTTIME", mono: false },
  ].filter((item) => !isBlankValue(raw[item.key]));

  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-center gap-3">
        <Button variant="ghost" size="icon-sm" asChild aria-label="返回总览">
          <Link to="/">
            <ArrowLeft />
          </Link>
        </Button>
        <div className="min-w-0 flex-1">
          <div className="flex flex-wrap items-center gap-2">
            <h1 className="truncate text-xl font-bold tracking-tight">{ups.name}</h1>
            <StatusBadge status={ups.status} />
            {!ups.enabled ? <Badge variant="muted">已停用</Badge> : null}
            {muted ? (
              <Badge variant="warning">
                <BellOff className="size-3" />
                静默中
              </Badge>
            ) : null}
          </div>
          <p className="mt-0.5 text-xs text-muted-foreground">
            {ups.host}:{ups.port} · {ups.role === "slave" ? "从节点" : "主节点"}
            {ups.hostname ? ` · ${ups.hostname}` : ""}
          </p>
        </div>
        <div className="flex items-center gap-2">
          {muted ? (
            <Button
              variant="outline"
              size="sm"
              onClick={() => unmuteMutation.mutate()}
              disabled={unmuteMutation.isPending}
            >
              <BellRing />
              取消静默
            </Button>
          ) : (
            <Button variant="outline" size="sm" onClick={() => setMuteOpen(true)}>
              <BellOff />
              静默
            </Button>
          )}
          <Button variant="outline" size="sm" onClick={() => setEditOpen(true)}>
            <Pencil />
            编辑
          </Button>
          <Button
            variant="outline"
            size="sm"
            className="text-destructive hover:text-destructive"
            onClick={() => setDeleteOpen(true)}
          >
            <Trash2 />
            删除
          </Button>
        </div>
      </div>

      {muted ? (
        <div className="flex flex-col gap-3 rounded-xl border border-warning/30 bg-warning/10 px-4 py-3 sm:flex-row sm:items-center sm:justify-between">
          <div className="flex items-start gap-2 text-xs text-warning">
            <BellOff className="mt-0.5 size-4 shrink-0" />
            <div className="leading-relaxed">
              <div className="font-medium">
                告警通知已静默至 {formatDateTime(ups.muted_until)}
                {ups.mute_reason ? `（${ups.mute_reason}）` : ""}
              </div>
              <div className="text-[11px] opacity-80">静默期间事件仍会记录，但不会发送通知。</div>
            </div>
          </div>
          <Button
            variant="outline"
            size="sm"
            onClick={() => unmuteMutation.mutate()}
            disabled={unmuteMutation.isPending}
          >
            <BellRing />
            取消静默
          </Button>
        </div>
      ) : null}

      <Card>
        <CardContent className="flex flex-col gap-4 p-5 md:flex-row md:items-center md:justify-between">
          <div className="flex items-center gap-4">
            <div className={cn("flex size-14 shrink-0 items-center justify-center rounded-2xl", statusBg)}>
              <Power className="size-7" />
            </div>
            <div className="min-w-0">
              <div className="flex flex-wrap items-center gap-2">
                <span className="text-lg font-bold">{statusMeta[ups.status]?.label ?? "未知"}</span>
                {!ups.enabled ? <Badge variant="muted">采集已停用</Badge> : null}
              </div>
              <p className="mt-1 text-xs text-muted-foreground">
                最近成功采集 {relativeTime(ups.updated_at)} · {formatDateTime(ups.updated_at)}
              </p>
              {ups.last_error ? (
                <p className="mt-1 break-all text-xs text-destructive">最近错误：{ups.last_error}</p>
              ) : null}
            </div>
          </div>
          <div className="grid grid-cols-3 gap-4 md:gap-6">
            <Stat label="节点角色" value={ups.role === "master" ? "主节点" : "从节点"} />
            <Stat label="从节点" value={String(ups.children.length)} />
            <Stat label="连续失败" value={String(ups.comm_failures)} />
          </div>
        </CardContent>
      </Card>

      <div className="space-y-3">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div>
            <h2 className="text-base font-semibold">实时指标</h2>
            <p className="text-[11px] text-muted-foreground">
              {metrics.length > 0
                ? `共 ${metrics.length} 项可用字段，当前显示 ${visibleMetrics.length} 项`
                : "等待首次成功采集后展示 UPS 上报的字段"}
            </p>
          </div>
          <Button variant="outline" size="sm" onClick={() => setMetricsOpen(true)}>
            <SlidersHorizontal />
            管理指标
          </Button>
        </div>
        {visibleMetrics.length > 0 ? (
          <div className="grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-6">
            {visibleMetrics.map((metric) => (
              <MetricTile
                key={metric.key}
                icon={metric.icon}
                label={metric.label}
                value={metric.value}
                unit={metric.unit}
              />
            ))}
          </div>
        ) : (
          <div className="rounded-xl border border-dashed bg-card px-4 py-8 text-center text-xs text-muted-foreground">
            {metrics.length > 0
              ? "当前已隐藏全部指标，可通过「管理指标」选择要显示的字段。"
              : "暂无实时指标，请等待首次成功采集。"}
          </div>
        )}
      </div>

      <AlertRulesCard upsId={ups.id} />

      <div className="space-y-3">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div>
            <h2 className="text-base font-semibold">历史曲线</h2>
            <p className="text-[11px] text-muted-foreground">
              {samplesQuery.data
                ? `采样精度 ${samplesQuery.data.step} · ${points.length} 个数据点`
                : "加载中…"}
            </p>
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <Button
              variant="outline"
              size="sm"
              onClick={handleExportSamples}
              disabled={exporting || points.length === 0}
            >
              {exporting ? <Loader2 className="animate-spin" /> : <Download />}
              导出 CSV
            </Button>
            <div className="flex flex-wrap gap-1 rounded-lg bg-muted p-1">
              {RANGES.map((r) => (
                <button
                  key={r.key}
                  type="button"
                  onClick={() => setRangeKey(r.key)}
                  className={cn(
                    "rounded-md px-2.5 py-1 text-xs transition-colors",
                    rangeKey === r.key
                      ? "bg-card font-medium text-foreground shadow-sm"
                      : "text-muted-foreground hover:text-foreground",
                  )}
                >
                  {r.label}
                </button>
              ))}
            </div>
          </div>
        </div>
        <HistoryCharts points={points} span={range.seconds} loading={samplesQuery.isFetching} />
      </div>

      <div className="grid gap-4 lg:grid-cols-2">
        <Card>
          <CardHeader className="p-4 pb-2">
            <CardTitle className="text-sm">设备信息</CardTitle>
          </CardHeader>
          <CardContent className="grid grid-cols-2 gap-x-4 gap-y-4 p-4 pt-2">
            <InfoRow label="型号" value={ups.model || "—"} />
            <InfoRow label="序列号" value={ups.serialno || "—"} mono />
            <InfoRow label="固件版本" value={ups.firmware || "—"} mono />
            <InfoRow label="主机名" value={ups.hostname || "—"} />
            <InfoRow label="采集地址" value={`${ups.host}:${ups.port}`} mono />
            <InfoRow label="采集协议" value={ups.protocol === "nut" ? "NUT upsd" : "apcupsd NIS"} />
            {ups.protocol === "nut" ? (
              <InfoRow label="NUT UPS 名称" value={ups.nut_name || "ups"} mono />
            ) : null}
            <InfoRow label="节点角色" value={ups.role === "master" ? "主节点" : "从节点"} />
            <InfoRow label="主节点地址" value={ups.master_host || "—"} mono />
            <InfoRow label="最近更新" value={relativeTime(ups.updated_at)} />
            <InfoRow label="电池安装日期" value={ups.battery_date || "—"} />
            <InfoRow
              label="电池使用时长"
              value={ups.battery_age_months >= 0 ? `${ups.battery_age_months} 个月` : "设备未上报"}
            />
            {extraInfo.map((item) => (
              <InfoRow
                key={item.key}
                label={item.label}
                value={raw[item.key].trim()}
                mono={item.mono}
              />
            ))}
            {batteryOld ? (
              <div className="col-span-2 rounded-lg border border-amber-500/30 bg-amber-500/10 px-3 py-2 text-xs leading-relaxed text-amber-700 dark:text-amber-300">
                电池已使用 {ups.battery_age_months} 个月，达到提醒阈值 {batteryAgeLimit} 个月，建议安排更换并做一次断电自检。
              </div>
            ) : null}
          </CardContent>
        </Card>

        <Card>
          <CardHeader className="flex-row items-center justify-between gap-2 p-4 pb-2">
            <CardTitle className="text-sm">主从关系</CardTitle>
            <LinkBadge state={ups.link_state} hint={ups.link_hint} />
          </CardHeader>
          <CardContent className="space-y-3 p-4 pt-2">
            {ups.role === "slave" ? (
              <div className="flex items-center justify-between gap-3 text-sm">
                <span className="text-muted-foreground">主节点地址</span>
                <span className="truncate font-mono">{ups.master_host || "—"}</span>
              </div>
            ) : null}

            {ups.parent_id != null ? (
              <div className="flex items-center justify-between gap-3 text-sm">
                <span className="text-muted-foreground">已关联主节点</span>
                <span className="truncate">{parent?.name ?? `#${ups.parent_id}`}</span>
              </div>
            ) : ups.role === "slave" && !ups.link_hint ? (
              <p className="rounded-lg bg-muted/60 px-3 py-2 text-xs leading-relaxed text-muted-foreground">
                还没有匹配到主节点。请确认主节点地址与 ups 表中的 host 或主机名一致。
              </p>
            ) : null}

            {ups.link_hint ? (
              <p className="rounded-lg border border-warning/25 bg-warning/10 px-3 py-2 text-xs leading-relaxed text-warning">
                {ups.link_hint}
              </p>
            ) : null}

            {ups.children.length > 0 ? (
              <div className="space-y-1.5">
                <div className="text-[11px] text-muted-foreground">从节点</div>
                {ups.children.map((child) => (
                  <Link
                    key={child.id}
                    to={`/ups/${child.id}`}
                    className="flex items-center justify-between gap-2 rounded-lg border px-3 py-2 text-sm transition-colors hover:bg-accent"
                  >
                    <div className="min-w-0">
                      <div className="truncate font-medium">{child.name}</div>
                      <div className="truncate text-[11px] text-muted-foreground">{child.host}</div>
                    </div>
                    <StatusBadge status={child.status} />
                  </Link>
                ))}
              </div>
            ) : null}

            <div className="flex flex-wrap gap-2 pt-1">
              {ups.parent_id != null && ups.link_state !== "confirmed" ? (
                <Button
                  size="sm"
                  variant="outline"
                  onClick={() => linkMutation.mutate("confirm")}
                  disabled={linkMutation.isPending}
                >
                  <Link2 />
                  确认关联
                </Button>
              ) : null}
              {ups.parent_id != null || ups.link_state ? (
                <Button
                  size="sm"
                  variant="outline"
                  onClick={() => linkMutation.mutate("unlink")}
                  disabled={linkMutation.isPending}
                >
                  <Unlink />
                  解除关联
                </Button>
              ) : null}
              {ups.parent_id == null && !ups.link_state && ups.role === "master" && ups.children.length === 0 ? (
                <p className="text-xs text-muted-foreground">当前节点没有关联的主从关系。</p>
              ) : null}
            </div>
          </CardContent>
        </Card>
      </div>

      <Card>
        <CardHeader className="flex-row items-center justify-between p-4 pb-2">
          <CardTitle className="text-sm">最近事件</CardTitle>
          <Button variant="link" size="sm" className="h-auto px-0" asChild>
            <Link to={`/events?ups=${ups.id}`}>查看全部</Link>
          </Button>
        </CardHeader>
        <CardContent className="p-4 pt-0">
          {events.length > 0 ? (
            <div className="divide-y">
              {events.map((event) => (
                <EventItem key={event.id} event={event} compact />
              ))}
            </div>
          ) : (
            <p className="py-6 text-center text-xs text-muted-foreground">暂无事件记录</p>
          )}
        </CardContent>
      </Card>

      <Dialog open={muteOpen} onOpenChange={setMuteOpen}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>静默告警通知</DialogTitle>
          </DialogHeader>
          <div className="space-y-4">
            <div className="space-y-2">
              <Label>静默时长</Label>
              <div className="grid grid-cols-2 gap-2 sm:grid-cols-4">
                {MUTE_OPTIONS.map((option) => (
                  <button
                    key={option.minutes}
                    type="button"
                    onClick={() => setMuteMinutes(option.minutes)}
                    className={cn(
                      "rounded-lg border px-3 py-2 text-xs transition-colors",
                      muteMinutes === option.minutes
                        ? "border-primary bg-primary/10 font-medium text-primary"
                        : "hover:bg-accent",
                    )}
                  >
                    {option.label}
                  </button>
                ))}
              </div>
            </div>
            <div className="space-y-2">
              <Label htmlFor="mute-reason">原因（可选）</Label>
              <Input
                id="mute-reason"
                value={muteReason}
                onChange={(e) => setMuteReason(e.target.value)}
                maxLength={120}
                placeholder="如：机房维护、电池更换"
              />
            </div>
            <p className="text-[11px] leading-relaxed text-muted-foreground">
              静默期间仍会记录事件，只是不发送通知；到期后自动恢复推送。
            </p>
          </div>
          <DialogFooter>
            <Button variant="outline" onClick={() => setMuteOpen(false)}>
              取消
            </Button>
            <Button onClick={() => muteMutation.mutate()} disabled={muteMutation.isPending}>
              <BellOff />
              开始静默
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <UpsFormDialog open={editOpen} onOpenChange={setEditOpen} ups={ups} />

      <MetricsDialog
        open={metricsOpen}
        onOpenChange={setMetricsOpen}
        upsId={upsId}
        metrics={metrics}
      />

      <ConfirmDialog
        open={deleteOpen}
        onOpenChange={setDeleteOpen}
        title={`删除「${ups.name}」？`}
        description="删除后将停止采集，并移除相关的历史采样与事件记录，该操作不可恢复。"
        confirmText="删除"
        destructive
        loading={deleteMutation.isPending}
        onConfirm={() => deleteMutation.mutate()}
      />
    </div>
  );
}
