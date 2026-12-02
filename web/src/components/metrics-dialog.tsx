import { useEffect, useState } from "react";
import { SlidersHorizontal } from "lucide-react";
import { useMetricSelection, type UpsMetric } from "@/lib/metrics";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Switch } from "@/components/ui/switch";

interface MetricsDialogProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  upsId: number;
  metrics: UpsMetric[];
}

export function MetricsDialog({ open, onOpenChange, upsId, metrics }: MetricsDialogProps) {
  const { keys, save } = useMetricSelection(upsId);
  const [draft, setDraft] = useState<Set<string>>(new Set());
  const availableKey = metrics.map((metric) => metric.key).join("|");

  useEffect(() => {
    if (!open) return;
    const available = availableKey ? availableKey.split("|") : [];
    setDraft(new Set(keys === null ? available : available.filter((key) => keys.includes(key))));
    // 仅在打开弹窗或可用指标变化时同步选择，避免轮询刷新覆盖未保存的勾选。
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open, upsId, availableKey]);

  function toggle(key: string) {
    setDraft((prev) => {
      const next = new Set(prev);
      if (next.has(key)) next.delete(key);
      else next.add(key);
      return next;
    });
  }

  function handleSave() {
    const all = metrics.map((metric) => metric.key);
    const selected = all.filter((key) => draft.has(key));
    save(selected.length === all.length ? null : selected);
    onOpenChange(false);
  }

  function handleReset() {
    save(null);
    onOpenChange(false);
  }

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-w-md">
        <DialogHeader>
          <DialogTitle className="flex items-center gap-2">
            <SlidersHorizontal className="size-4" />
            管理指标
          </DialogTitle>
          <DialogDescription>
            选择要展示在卡片上的字段，已选 {draft.size} / 共 {metrics.length} 项。选择仅保存在当前浏览器。
          </DialogDescription>
        </DialogHeader>

        {metrics.length === 0 ? (
          <p className="rounded-lg bg-muted/60 px-3 py-6 text-center text-xs text-muted-foreground">
            尚未采集到可展示的字段，请等待首次成功采集。
          </p>
        ) : (
          <>
            <div className="flex items-center gap-1">
              <Button
                type="button"
                variant="ghost"
                size="sm"
                onClick={() => setDraft(new Set(metrics.map((metric) => metric.key)))}
              >
                全选
              </Button>
              <Button type="button" variant="ghost" size="sm" onClick={() => setDraft(new Set())}>
                清空
              </Button>
            </div>
            <div className="-mx-1 max-h-[52vh] space-y-1.5 overflow-y-auto px-1">
              {metrics.map((metric) => {
                const Icon = metric.icon;
                return (
                  <div
                    key={metric.key}
                    className="flex cursor-pointer items-center justify-between gap-3 rounded-lg border px-3 py-2.5 transition-colors hover:bg-accent/50"
                    onClick={() => toggle(metric.key)}
                  >
                    <div className="min-w-0">
                      <div className="flex flex-wrap items-center gap-1.5 text-sm font-medium">
                        <Icon className="size-3.5 text-muted-foreground" />
                        {metric.label}
                        <span className="font-mono text-[10px] font-normal text-muted-foreground">
                          {metric.key}
                        </span>
                      </div>
                      <div className="mt-0.5 truncate text-xs text-muted-foreground">
                        当前值 {metric.value}
                        {metric.unit ? ` ${metric.unit}` : ""}
                      </div>
                    </div>
                    <Switch checked={draft.has(metric.key)} aria-label={`显示 ${metric.label}`} />
                  </div>
                );
              })}
            </div>
          </>
        )}

        <DialogFooter>
          <Button
            type="button"
            variant="ghost"
            size="sm"
            className="sm:mr-auto"
            onClick={handleReset}
            disabled={metrics.length === 0}
          >
            恢复默认
          </Button>
          <Button type="button" variant="outline" size="sm" onClick={() => onOpenChange(false)}>
            取消
          </Button>
          <Button type="button" size="sm" onClick={handleSave} disabled={metrics.length === 0}>
            保存
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
