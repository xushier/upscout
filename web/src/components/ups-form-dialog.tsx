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
  const [role, setRole] = useState<"master" | "slave">("master");
  const [masterHost, setMasterHost] = useState("");
  const [enabled, setEnabled] = useState(true);
  const [error, setError] = useState("");

  useEffect(() => {
    if (!open) return;
    setName(ups?.name ?? "");
    setHost(ups?.host ?? "");
    setPort(String(ups?.port ?? 3551));
    setRole(ups?.role ?? "master");
    setMasterHost(ups?.master_host ?? "");
    setEnabled(ups?.enabled ?? true);
    setError("");
  }, [open, ups]);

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
    if (role === "slave" && !masterHost.trim()) return setError("从节点需要填写主节点地址");
    mutation.mutate({
      name: name.trim(),
      host: host.trim(),
      port: portNum,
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
          <DialogDescription>填写 apcupsd 所在机器的 NIS 地址（默认端口 3551）</DialogDescription>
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

          <div className="grid grid-cols-2 gap-3">
            <div className="space-y-1.5">
              <Label>节点角色</Label>
              <Select value={role} onValueChange={(v) => setRole(v as "master" | "slave")}>
                <SelectTrigger>
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="master">主节点（USB 连接 UPS）</SelectItem>
                  <SelectItem value="slave">从节点（NIS 网络读取）</SelectItem>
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
