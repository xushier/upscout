import { useEffect, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { BellRing, Loader2, Pencil, Plus, Trash2 } from "lucide-react";
import { toast } from "sonner";
import { api, ApiError } from "@/lib/api";
import type { AlertMetric, AlertOp, AlertRule, Level } from "@/lib/types";
import { levelMeta } from "@/lib/format";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Switch } from "@/components/ui/switch";
import { ConfirmDialog } from "@/components/confirm-dialog";

const METRICS: { value: AlertMetric; label: string; unit: string }[] = [
  { value: "load", label: "负载", unit: "%" },
  { value: "itemp", label: "温度", unit: "°C" },
  { value: "linev", label: "输入电压", unit: "V" },
  { value: "timeleft", label: "剩余续航", unit: "分钟" },
  { value: "bcharge", label: "电池电量", unit: "%" },
];

function metricMeta(metric: AlertMetric) {
  return METRICS.find((m) => m.value === metric) ?? METRICS[0];
}

function thresholdText(value: number) {
  return Number.isInteger(value) ? String(value) : value.toFixed(1);
}

function ruleCondition(rule: Pick<AlertRule, "metric" | "op" | "threshold">) {
  const meta = metricMeta(rule.metric);
  return `${meta.label} ${rule.op === "lt" ? "低于" : "高于"} ${thresholdText(rule.threshold)}${meta.unit}`;
}

export function AlertRulesCard({
  upsId,
  title = "告警规则",
  description = "按负载、温度、电压、续航等指标自定义触发条件，命中后写入事件并按渠道推送；全局规则可在设置页添加",
  emptyHint = "还没有自定义规则。可添加例如「负载高于 80% 持续 60 秒」的告警。",
}: {
  upsId: number;
  title?: string;
  description?: string;
  emptyHint?: string;
}) {
  const qc = useQueryClient();
  const [dialogOpen, setDialogOpen] = useState(false);
  const [editing, setEditing] = useState<AlertRule | null>(null);
  const [deleting, setDeleting] = useState<AlertRule | null>(null);

  const [metric, setMetric] = useState<AlertMetric>("load");
  const [op, setOp] = useState<AlertOp>("gt");
  const [threshold, setThreshold] = useState("80");
  const [duration, setDuration] = useState("0");
  const [level, setLevel] = useState<Level>("warning");
  const [enabled, setEnabled] = useState(true);

  const global = upsId === 0;
  const query = useQuery({
    queryKey: ["alerts", upsId, global ? "global" : "ups"],
    queryFn: () => api.alerts(upsId, global ? "global" : undefined),
  });

  useEffect(() => {
    if (!dialogOpen) return;
    setMetric(editing?.metric ?? "load");
    setOp(editing?.op ?? "gt");
    setThreshold(String(editing?.threshold ?? 80));
    setDuration(String(editing?.duration ?? 0));
    setLevel(editing?.level ?? "warning");
    setEnabled(editing?.enabled ?? true);
  }, [dialogOpen, editing]);

  const saveMutation = useMutation({
    mutationFn: () => {
      const body = {
        metric,
        op,
        threshold: Number(threshold),
        duration: Number(duration),
        level,
        enabled,
      };
      return editing ? api.updateAlert(editing.id, body) : api.createAlert({ ...body, ups_id: upsId });
    },
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["alerts", upsId] });
      toast.success(editing ? "规则已更新" : "规则已添加");
      setDialogOpen(false);
    },
    onError: (err) => toast.error(err instanceof ApiError ? err.message : "保存规则失败"),
  });

  const deleteMutation = useMutation({
    mutationFn: (id: number) => api.deleteAlert(id),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["alerts", upsId] });
      toast.success("规则已删除");
      setDeleting(null);
    },
    onError: (err) => toast.error(err instanceof ApiError ? err.message : "删除规则失败"),
  });

  function openCreate() {
    setEditing(null);
    setDialogOpen(true);
  }

  function openEdit(rule: AlertRule) {
    setEditing(rule);
    setDialogOpen(true);
  }

  function onSubmit() {
    const value = Number(threshold);
    if (threshold.trim() === "" || !Number.isFinite(value)) {
      return toast.error("请填写有效阈值");
    }
    const seconds = Number(duration);
    if (!Number.isInteger(seconds) || seconds < 0 || seconds > 86400) {
      return toast.error("持续时间需在 0-86400 秒之间");
    }
    saveMutation.mutate();
  }

  const rules = query.data?.items ?? [];
  const unit = metricMeta(metric).unit;

  return (
    <Card>
      <CardHeader className="flex-row flex-wrap items-center justify-between gap-2 p-4 pb-2">
        <div>
          <CardTitle className="text-sm">{title}</CardTitle>
          <CardDescription className="mt-1 text-xs">{description}</CardDescription>
        </div>
        <Button variant="outline" size="sm" onClick={openCreate}>
          <Plus />
          添加规则
        </Button>
      </CardHeader>
      <CardContent className="p-4 pt-2">
        {query.isLoading ? (
          <div className="space-y-2 py-2">
            {[0, 1].map((i) => (
              <div key={i} className="h-12 animate-pulse rounded-lg bg-muted" />
            ))}
          </div>
        ) : query.isError ? (
          <p className="py-4 text-center text-xs text-muted-foreground">
            {query.error instanceof ApiError ? query.error.message : "读取告警规则失败，请稍后重试"}
          </p>
        ) : rules.length === 0 ? (
          <p className="py-4 text-center text-xs text-muted-foreground">{emptyHint}</p>
        ) : (
          <div className="divide-y">
            {rules.map((rule) => (
              <div key={rule.id} className="flex items-center gap-3 py-3">
                <div className="flex size-9 shrink-0 items-center justify-center rounded-lg bg-primary/10 text-primary">
                  <BellRing className="size-4" />
                </div>
                <div className="min-w-0 flex-1">
                  <div className="flex flex-wrap items-center gap-2">
                    <span className="truncate text-sm font-medium">{ruleCondition(rule)}</span>
                    <span
                      className={`rounded-full border px-1.5 py-0 text-[10px] font-medium leading-4 ${levelMeta[rule.level].badge}`}
                    >
                      {levelMeta[rule.level].label}
                    </span>
                    {!rule.enabled ? <Badge variant="muted">已停用</Badge> : null}
                  </div>
                  <p className="mt-0.5 text-[11px] text-muted-foreground">
                    持续 {rule.duration > 0 ? `${rule.duration} 秒` : "立即触发"}
                  </p>
                </div>
                <Button
                  variant="ghost"
                  size="icon-sm"
                  className="text-muted-foreground"
                  onClick={() => openEdit(rule)}
                  aria-label="编辑规则"
                >
                  <Pencil />
                </Button>
                <Button
                  variant="ghost"
                  size="icon-sm"
                  className="text-muted-foreground hover:text-destructive"
                  onClick={() => setDeleting(rule)}
                  aria-label="删除规则"
                >
                  <Trash2 />
                </Button>
              </div>
            ))}
          </div>
        )}
      </CardContent>

      <Dialog open={dialogOpen} onOpenChange={setDialogOpen}>
        <DialogContent className="max-w-md">
          <DialogHeader>
            <DialogTitle>{editing ? "编辑告警规则" : "添加告警规则"}</DialogTitle>
            <DialogDescription>
              {global
                ? "规则对所有 UPS 生效，指标越界并持续达到设定时间后触发告警"
                : "指标越界并持续达到设定时间后触发告警"}
            </DialogDescription>
          </DialogHeader>
          <div className="space-y-4">
            <div className="grid grid-cols-2 gap-3">
              <div className="space-y-1.5">
                <Label>指标</Label>
                <Select value={metric} onValueChange={(v) => setMetric(v as AlertMetric)}>
                  <SelectTrigger>
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    {METRICS.map((m) => (
                      <SelectItem key={m.value} value={m.value}>
                        {m.label}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              </div>
              <div className="space-y-1.5">
                <Label>比较方式</Label>
                <Select value={op} onValueChange={(v) => setOp(v as AlertOp)}>
                  <SelectTrigger>
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="gt">高于</SelectItem>
                    <SelectItem value="lt">低于</SelectItem>
                  </SelectContent>
                </Select>
              </div>
            </div>

            <div className="grid grid-cols-2 gap-3">
              <div className="space-y-1.5">
                <Label htmlFor="rule-threshold">阈值（{unit}）</Label>
                <Input
                  id="rule-threshold"
                  type="number"
                  step="0.1"
                  value={threshold}
                  onChange={(e) => setThreshold(e.target.value)}
                />
              </div>
              <div className="space-y-1.5">
                <Label htmlFor="rule-duration">持续时间（秒）</Label>
                <Input
                  id="rule-duration"
                  type="number"
                  min={0}
                  max={86400}
                  value={duration}
                  onChange={(e) => setDuration(e.target.value)}
                />
              </div>
            </div>
            <p className="text-[11px] leading-relaxed text-muted-foreground">
              持续时间填 0 表示条件一满足就触发；指标恢复后会自动写入恢复事件。
            </p>

            <div className="grid grid-cols-2 gap-3">
              <div className="space-y-1.5">
                <Label>告警级别</Label>
                <Select value={level} onValueChange={(v) => setLevel(v as Level)}>
                  <SelectTrigger>
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="warning">警告</SelectItem>
                    <SelectItem value="critical">严重</SelectItem>
                  </SelectContent>
                </Select>
              </div>
              <div className="space-y-1.5">
                <Label>规则状态</Label>
                <div className="flex h-10 items-center gap-2 rounded-lg border border-input bg-card px-3">
                  <Switch checked={enabled} onCheckedChange={setEnabled} />
                  <span className="text-sm text-muted-foreground">{enabled ? "启用" : "停用"}</span>
                </div>
              </div>
            </div>
          </div>
          <DialogFooter>
            <Button variant="outline" onClick={() => setDialogOpen(false)}>
              取消
            </Button>
            <Button onClick={onSubmit} disabled={saveMutation.isPending}>
              {saveMutation.isPending ? <Loader2 className="animate-spin" /> : null}
              保存规则
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <ConfirmDialog
        open={deleting !== null}
        onOpenChange={(open) => {
          if (!open) setDeleting(null);
        }}
        title="删除该告警规则？"
        description={deleting ? `删除后将不再监控「${ruleCondition(deleting)}」。` : ""}
        confirmText="删除"
        destructive
        loading={deleteMutation.isPending}
        onConfirm={() => {
          if (deleting) deleteMutation.mutate(deleting.id);
        }}
      />
    </Card>
  );
}
