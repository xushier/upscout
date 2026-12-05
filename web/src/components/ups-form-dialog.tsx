import { useEffect, useState, type FormEvent } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { Loader2 } from "lucide-react";
import { toast } from "sonner";
import { api, ApiError, type UpsInput } from "@/lib/api";
import type { Ups } from "@/lib/types";
import { Button } from "@/components/ui/button";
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

interface UpsFormDialogProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  ups: Ups | null;
}

export function UpsFormDialog({ open, onOpenChange, ups }: UpsFormDialogProps) {
  const qc = useQueryClient();
  const [name, setName] = useState("");
  const [host, setHost] = useState("");
  const [port, setPort] = useState("3551");
  const [protocol, setProtocol] = useState<"apcupsd" | "nut">("apcupsd");
  const [nutName, setNutName] = useState("ups");
  const [role, setRole] = useState<"master" | "slave">("master");
  const [masterHost, setMasterHost] = useState("");
  const [batteryDate, setBatteryDate] = useState("");
  const [enabled, setEnabled] = useState(true);
  const [error, setError] = useState("");

  useEffect(() => {
    if (!open) return;
    setName(ups?.name ?? "");
    setHost(ups?.host ?? "");
    setPort(String(ups?.port ?? (ups?.protocol === "nut" ? 3493 : 3551)));
    setProtocol(ups?.protocol === "nut" ? "nut" : "apcupsd");
    setNutName(ups?.nut_name || "ups");
    setRole(ups?.role ?? "master");
    setMasterHost(ups?.master_host ?? "");
    setBatteryDate(ups?.battery_date_manual ?? "");
    setEnabled(ups?.enabled ?? true);
    setError("");
  }, [open, ups]);

  function handleProtocolChange(value: string) {
    const next = value === "nut" ? "nut" : "apcupsd";
    setProtocol(next);
    if (port === "" || port === "3551" || port === "3493") {
      setPort(next === "nut" ? "3493" : "3551");
    }
  }

  const mutation = useMutation({
    mutationFn: (body: UpsInput) => (ups ? api.updateUps(ups.id, body) : api.createUps(body)),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["ups"] });
      toast.success(ups ? "UPS 已更新" : "UPS 已添加");
      onOpenChange(false);
    },
    onError: (err) => {
      setError(err instanceof ApiError ? err.message : "保存失败，请稍后重试");
    },
  });

  function onSubmit(e: FormEvent) {
    e.preventDefault();
    setError("");
    const portNum = Number(port);
    if (!name.trim()) return setError("请填写名称");
    if (!host.trim()) return setError("请填写主机地址");
    if (!/^\d+$/.test(port) || portNum < 1 || portNum > 65535) return setError("端口需在 1-65535 之间");
    if (protocol === "nut" && /[\s"']/.test(nutName.trim())) return setError("NUT UPS 名称不能包含空格或引号");
    if (role === "slave" && !masterHost.trim()) return setError("从节点需要填写主节点地址");
    mutation.mutate({
      name: name.trim(),
      host: host.trim(),
      port: portNum,
      protocol,
      nut_name: protocol === "nut" ? nutName.trim() || "ups" : "ups",
      battery_date: batteryDate,
      role,
      master_host: role === "slave" ? masterHost.trim() : "",
      enabled,
    });
  }

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{ups ? "编辑 UPS" : "添加 UPS"}</DialogTitle>
          <DialogDescription>
            {protocol === "nut"
              ? "填写 NUT upsd 地址与 UPS 名称（默认端口 3493）"
              : "填写 apcupsd 所在机器的 NIS 地址（默认端口 3551）"}
          </DialogDescription>
        </DialogHeader>
        <form onSubmit={onSubmit} className="space-y-4">
          <div className="space-y-1.5">
            <Label htmlFor="ups-name">名称</Label>
            <Input
              id="ups-name"
              placeholder="例如：机房 UPS"
              value={name}
              onChange={(e) => setName(e.target.value)}
            />
          </div>

          <div className="grid grid-cols-[1fr_100px] gap-3">
            <div className="space-y-1.5">
              <Label htmlFor="ups-host">主机地址</Label>
              <Input
                id="ups-host"
                placeholder="IP 或域名"
                value={host}
                onChange={(e) => setHost(e.target.value)}
              />
            </div>
            <div className="space-y-1.5">
              <Label htmlFor="ups-port">端口</Label>
              <Input
                id="ups-port"
                inputMode="numeric"
                value={port}
                onChange={(e) => setPort(e.target.value)}
              />
            </div>
          </div>

          <div className="space-y-1.5">
            <Label>服务类型</Label>
            <Select value={protocol} onValueChange={handleProtocolChange}>
              <SelectTrigger>
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="apcupsd">apcupsd（NIS，默认端口 3551）</SelectItem>
                <SelectItem value="nut">NUT upsd（默认端口 3493）</SelectItem>
              </SelectContent>
            </Select>
          </div>

          {protocol === "nut" ? (
            <div className="space-y-1.5">
              <Label htmlFor="ups-nut-name">NUT UPS 名称</Label>
              <Input
                id="ups-nut-name"
                placeholder="ups"
                value={nutName}
                onChange={(e) => setNutName(e.target.value)}
              />
              <p className="text-[11px] leading-relaxed text-muted-foreground">
                即 upsc -l 列出的 UPS 名称，同一 NUT 服务器可添加多台 UPS
              </p>
            </div>
          ) : null}

          <div className="grid grid-cols-2 gap-3">
            <div className="space-y-1.5">
              <Label>节点角色</Label>
              <Select value={role} onValueChange={(v) => setRole(v as "master" | "slave")}>
                <SelectTrigger>
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="master">主节点（本机连接 UPS）</SelectItem>
                  <SelectItem value="slave">从节点（网络读取主节点）</SelectItem>
                </SelectContent>
              </Select>
            </div>
            <div className="space-y-1.5">
              <Label>采集状态</Label>
              <div className="flex h-10 items-center gap-2 rounded-lg border border-input bg-card px-3">
                <Switch checked={enabled} onCheckedChange={setEnabled} />
                <span className="text-sm text-muted-foreground">{enabled ? "启用采集" : "已停用"}</span>
              </div>
            </div>
          </div>

          {role === "slave" ? (
            <div className="space-y-1.5">
              <Label htmlFor="ups-master">主节点地址</Label>
              <Input
                id="ups-master"
                placeholder="主节点所在机器的 IP 或主机名"
                value={masterHost}
                onChange={(e) => setMasterHost(e.target.value)}
              />
              <p className="text-[11px] leading-relaxed text-muted-foreground">
                用于推断主从关系，可填写主节点的 host 地址或系统主机名
              </p>
            </div>
          ) : null}

          <div className="space-y-1.5">
            <Label htmlFor="ups-battery-date">电池安装日期（可选）</Label>
            <Input
              id="ups-battery-date"
              type="date"
              value={batteryDate}
              onChange={(e) => setBatteryDate(e.target.value)}
            />
            <p className="text-[11px] leading-relaxed text-muted-foreground">
              用于电池月龄提醒；留空则使用设备上报的 BATTDATE
            </p>
          </div>

          {error ? (
            <div className="rounded-lg border border-destructive/25 bg-destructive/10 px-3 py-2 text-xs text-destructive">
              {error}
            </div>
          ) : null}

          <DialogFooter>
            <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
              取消
            </Button>
            <Button type="submit" disabled={mutation.isPending}>
              {mutation.isPending ? <Loader2 className="animate-spin" /> : null}
              {ups ? "保存修改" : "添加 UPS"}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}
