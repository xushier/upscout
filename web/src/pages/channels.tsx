import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  Bell,
  BellRing,
  Bird,
  Building2,
  Loader2,
  Mail,
  Megaphone,
  MessageCircle,
  MessagesSquare,
  MoreHorizontal,
  Pencil,
  Plus,
  RefreshCw,
  Send,
  Server,
  Smartphone,
  Trash2,
  Webhook,
  type LucideIcon,
} from "lucide-react";
import { toast } from "sonner";
import { api, ApiError } from "@/lib/api";
import type { Channel, ChannelType, Level } from "@/lib/types";
import { channelTypeLabels } from "@/lib/channel-meta";
import { levelMeta } from "@/lib/format";
import { cn } from "@/lib/utils";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { Switch } from "@/components/ui/switch";
import { EmptyState } from "@/components/empty-state";
import { ConfirmDialog } from "@/components/confirm-dialog";
import { ChannelFormDialog } from "@/components/channel-form-dialog";

const typeIcons: Record<ChannelType, LucideIcon> = {
  ntfy: BellRing,
  gotify: Bell,
  webhook: Webhook,
  wecom_app: Building2,
  wecom_bot: MessagesSquare,
  telegram: Send,
  dingtalk: MessageCircle,
  feishu: Bird,
  bark: Smartphone,
  pushplus: Megaphone,
  serverchan: Server,
  smtp: Mail,
};

function levelVariant(level: Level): "default" | "warning" | "destructive" {
  if (level === "critical") return "destructive";
  if (level === "warning") return "warning";
  return "default";
}

function channelSummary(channel: Channel): string {
  const cfg = channel.config;
  const str = (key: string) => (typeof cfg[key] === "string" ? (cfg[key] as string) : "");
  switch (channel.type) {
    case "ntfy":
      return `${str("server")}/${str("topic")}`;
    case "gotify":
      return str("server");
    case "webhook":
      return `${(str("method") || "POST").toUpperCase()} ${str("url")}`;
    case "wecom_app":
      return `CorpID ${str("corpid") || "—"} · AgentID ${String(cfg.agentid ?? "—")}`;
    case "wecom_bot":
      return "群机器人 Webhook";
    case "telegram":
      return `Chat ${str("chat_id") || "—"}`;
    case "dingtalk":
      return "钉钉群机器人";
    case "feishu":
      return "飞书群机器人";
    case "bark":
      return str("server") || "https://api.day.app";
    case "pushplus":
      return str("topic") ? `群组 ${str("topic")}` : "一对一推送";
    case "serverchan":
      return "Server酱推送";
    default:
      return "";
  }
}

export default function ChannelsPage() {
  const qc = useQueryClient();
  const [formOpen, setFormOpen] = useState(false);
  const [editing, setEditing] = useState<Channel | null>(null);
  const [deleting, setDeleting] = useState<Channel | null>(null);

  const query = useQuery({
    queryKey: ["channels"],
    queryFn: api.channels,
    refetchInterval: 60_000,
  });

  const toggleMutation = useMutation({
    mutationFn: ({ id, enabled }: { id: number; enabled: boolean }) => api.updateChannel(id, { enabled }),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["channels"] }),
    onError: (err) => toast.error(err instanceof ApiError ? err.message : "更新渠道失败"),
  });

  const testMutation = useMutation({
    mutationFn: (id: number) => api.testChannel({ id }),
    onSuccess: (result) => {
      if (result.ok) {
        toast.success(`测试通知已发送 · ${result.latency_ms} ms`);
      } else {
        toast.error("测试通知发送失败", { description: result.error });
      }
    },
    onError: (err) => toast.error(err instanceof ApiError ? err.message : "测试失败"),
  });

  const deleteMutation = useMutation({
    mutationFn: (id: number) => api.deleteChannel(id),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["channels"] });
      toast.success("通知渠道已删除");
      setDeleting(null);
    },
    onError: (err) => toast.error(err instanceof ApiError ? err.message : "删除失败"),
  });

  const items = query.data?.items ?? [];

  function openCreate() {
    setEditing(null);
    setFormOpen(true);
  }

  function openEdit(channel: Channel) {
    setEditing(channel);
    setFormOpen(true);
  }

  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <h1 className="text-xl font-bold tracking-tight md:text-2xl">通知渠道</h1>
          <p className="mt-1 text-xs text-muted-foreground md:text-sm">
            断电、低电量与通信异常等事件会按级别推送到已启用的渠道
          </p>
        </div>
        <div className="flex items-center gap-2">
          <Button
            variant="outline"
            size="sm"
            onClick={() => query.refetch()}
            disabled={query.isFetching}
          >
            <RefreshCw className={cn(query.isFetching && "animate-spin")} />
            <span className="hidden sm:inline">刷新</span>
          </Button>
          <Button size="sm" onClick={openCreate}>
            <Plus />
            添加渠道
          </Button>
        </div>
      </div>

      {query.isError ? (
        <EmptyState
          icon={Megaphone}
          title="读取通知渠道失败"
          description={query.error instanceof ApiError ? query.error.message : "请稍后重试"}
          action={
            <Button variant="outline" size="sm" onClick={() => query.refetch()}>
              重试
            </Button>
          }
        />
      ) : query.isLoading ? (
        <div className="grid gap-3 lg:grid-cols-2">
          {[0, 1].map((i) => (
            <div key={i} className="h-24 animate-pulse rounded-xl border bg-card" />
          ))}
        </div>
      ) : items.length === 0 ? (
        <EmptyState
          icon={Megaphone}
          title="还没有通知渠道"
          description="添加 ntfy、Gotify、Webhook、企业微信或 Telegram 渠道，事件发生时自动推送。"
          action={
            <Button size="sm" onClick={openCreate}>
              <Plus />
              添加第一个渠道
            </Button>
          }
        />
      ) : (
        <div className="grid gap-3 lg:grid-cols-2">
          {items.map((channel) => {
            const Icon = typeIcons[channel.type] ?? Megaphone;
            const testing = testMutation.isPending && testMutation.variables === channel.id;
            return (
              <Card key={channel.id}>
                <CardContent className="p-4">
                  <div className="flex items-start gap-3">
                    <div className="flex size-10 shrink-0 items-center justify-center rounded-xl bg-primary/10 text-primary">
                      <Icon className="size-5" />
                    </div>
                    <div className="min-w-0 flex-1">
                      <div className="flex flex-wrap items-center gap-1.5">
                        <h3 className="truncate text-sm font-semibold">{channel.name}</h3>
                        <Badge variant="secondary" className="px-1.5 text-[10px]">
                          {channelTypeLabels[channel.type]}
                        </Badge>
                        <Badge variant={levelVariant(channel.min_level)} className="px-1.5 text-[10px]">
                          {channel.min_level === "critical" ? "仅严重" : `${levelMeta[channel.min_level].label}+`}
                        </Badge>
                        {!channel.enabled ? (
                          <Badge variant="muted" className="px-1.5 text-[10px]">
                            已停用
                          </Badge>
                        ) : null}
                      </div>
                      <p className="mt-1 truncate font-mono text-[11px] text-muted-foreground">
                        {channelSummary(channel)}
                      </p>
                      <p className="mt-0.5 text-[11px] text-muted-foreground">
                        冷却 {channel.cooldown > 0 ? `${channel.cooldown} 秒` : "关闭"}
                      </p>
                    </div>
                    <div className="flex shrink-0 items-center gap-0.5">
                      <Switch
                        checked={channel.enabled}
                        onCheckedChange={(enabled) => toggleMutation.mutate({ id: channel.id, enabled })}
                        aria-label={channel.enabled ? "停用渠道" : "启用渠道"}
                      />
                      <DropdownMenu>
                        <DropdownMenuTrigger asChild>
                          <Button variant="ghost" size="icon-sm" aria-label="更多操作">
                            {testing ? <Loader2 className="animate-spin" /> : <MoreHorizontal />}
                          </Button>
                        </DropdownMenuTrigger>
                        <DropdownMenuContent align="end">
                          <DropdownMenuItem
                            disabled={testing}
                            onClick={() => testMutation.mutate(channel.id)}
                          >
                            <Send />
                            测试通知
                          </DropdownMenuItem>
                          <DropdownMenuItem onClick={() => openEdit(channel)}>
                            <Pencil />
                            编辑
                          </DropdownMenuItem>
                          <DropdownMenuSeparator />
                          <DropdownMenuItem
                            className="text-destructive focus:text-destructive"
                            onClick={() => setDeleting(channel)}
                          >
                            <Trash2 />
                            删除
                          </DropdownMenuItem>
                        </DropdownMenuContent>
                      </DropdownMenu>
                    </div>
                  </div>
                </CardContent>
              </Card>
            );
          })}
        </div>
      )}

      <ChannelFormDialog open={formOpen} onOpenChange={setFormOpen} channel={editing} />

      <ConfirmDialog
        open={deleting !== null}
        onOpenChange={(open) => {
          if (!open) setDeleting(null);
        }}
        title={`删除「${deleting?.name ?? ""}」？`}
        description="删除后该渠道将不再接收任何通知，该操作不可恢复。"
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
