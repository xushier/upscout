import { useEffect, useState, type FormEvent } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { Loader2, Send } from "lucide-react";
import { toast } from "sonner";
import { api, ApiError } from "@/lib/api";
import type { Channel, ChannelInput, ChannelType, Level, TestResult } from "@/lib/types";
import { channelTypeDescriptions, channelTypeLabels } from "@/lib/channel-meta";
import { cn } from "@/lib/utils";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Input, Textarea } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Switch } from "@/components/ui/switch";

interface FieldSpec {
  key: string;
  label: string;
  placeholder?: string;
  help?: string;
  secret?: boolean;
  textarea?: boolean;
  kind?: "text" | "number";
  options?: { value: string; label: string }[];
}

const TYPE_FIELDS: Record<ChannelType, FieldSpec[]> = {
  ntfy: [
    { key: "server", label: "服务器地址", placeholder: "https://ntfy.sh" },
    { key: "topic", label: "Topic", placeholder: "upscout-alerts" },
    {
      key: "token",
      label: "访问令牌（可选）",
      secret: true,
      placeholder: "tk_xxxxxxxx",
      help: "启用鉴权时填写，留空表示匿名访问",
    },
    { key: "priority", label: "消息优先级（可选）", kind: "number", placeholder: "留空则按事件级别自动设置" },
  ],
  gotify: [
    { key: "server", label: "服务器地址", placeholder: "https://gotify.example.com" },
    { key: "token", label: "应用 Token", secret: true, placeholder: "A.xxxxxxxx" },
    { key: "priority", label: "消息优先级（可选）", kind: "number", placeholder: "留空则按事件级别自动设置" },
  ],
  webhook: [
    { key: "url", label: "Webhook URL", placeholder: "https://example.com/hook" },
    {
      key: "method",
      label: "请求方法",
      options: ["POST", "GET", "PUT", "PATCH", "DELETE"].map((m) => ({ value: m, label: m })),
    },
    {
      key: "headers",
      label: "自定义请求头（可选）",
      textarea: true,
      placeholder: '{"Authorization": "Bearer xxx"}',
      help: "填写 JSON 对象；留空时仅发送 Content-Type: application/json",
    },
    {
      key: "body_template",
      label: "请求体模板（可选）",
      textarea: true,
      placeholder: "留空时发送默认 JSON。支持 {{title}} {{message}} {{level}} {{event}} {{ups_name}} {{ups_host}} {{status}} {{timestamp}}",
      help: "自定义文本模板，占位符会在发送时替换为实际内容",
    },
  ],
  wecom_app: [
    { key: "corpid", label: "企业 ID（CorpID）", placeholder: "wwxxxxxxxx" },
    { key: "corpsecret", label: "应用 Secret", secret: true, placeholder: "应用管理中的 Secret" },
    { key: "agentid", label: "应用 AgentID", kind: "number", placeholder: "1000002" },
    { key: "touser", label: "接收人（可选）", placeholder: "@all", help: "成员账号或 @all，留空默认为 @all" },
  ],
  wecom_bot: [
    {
      key: "webhook_url",
      label: "群机器人 Webhook",
      placeholder: "https://qyapi.weixin.qq.com/cgi-bin/webhook/send?key=xxx",
    },
  ],
  telegram: [
    { key: "bot_token", label: "Bot Token", secret: true, placeholder: "123456:ABC-DEF..." },
    { key: "chat_id", label: "Chat ID", placeholder: "-1001234567890" },
    { key: "proxy", label: "代理地址（可选）", placeholder: "http://127.0.0.1:7890" },
  ],
  dingtalk: [
    {
      key: "webhook_url",
      label: "机器人 Webhook",
      placeholder: "https://oapi.dingtalk.com/robot/send?access_token=xxx",
    },
    {
      key: "secret",
      label: "加签密钥（可选）",
      secret: true,
      placeholder: "SECxxxxxxxx",
      help: "机器人安全设置选择「加签」时填写，用于计算签名",
    },
  ],
  feishu: [
    {
      key: "webhook_url",
      label: "机器人 Webhook",
      placeholder: "https://open.feishu.cn/open-apis/bot/v2/hook/xxx",
    },
    {
      key: "secret",
      label: "签名校验密钥（可选）",
      secret: true,
      placeholder: "机器人开启签名校验时填写",
    },
  ],
  bark: [
    {
      key: "server",
      label: "服务器地址（可选）",
      placeholder: "https://api.day.app",
      help: "留空使用官方地址，也可以填写自建 Bark 服务",
    },
    { key: "device_key", label: "设备 Key", secret: true, placeholder: "xxxxxxxxxxxx" },
    { key: "group", label: "分组（可选）", placeholder: "UPScout" },
  ],
  pushplus: [
    { key: "token", label: "Token", secret: true, placeholder: "xxxxxxxxxxxx" },
    { key: "topic", label: "群组编码（可选）", placeholder: "留空发送给自己" },
  ],
  serverchan: [
    { key: "sendkey", label: "SendKey", secret: true, placeholder: "SCTxxxxxxxx" },
  ],
  smtp: [
    { key: "host", label: "SMTP 服务器", placeholder: "smtp.example.com" },
    { key: "port", label: "端口", kind: "number", placeholder: "587" },
    {
      key: "encryption",
      label: "加密方式",
      options: [
        { value: "starttls", label: "STARTTLS（推荐，587）" },
        { value: "tls", label: "SSL/TLS（465）" },
        { value: "none", label: "不加密（25）" },
      ],
    },
    { key: "username", label: "用户名（可选）", placeholder: "alerts@example.com" },
    {
      key: "password",
      label: "密码 / 授权码",
      secret: true,
      placeholder: "邮箱授权码",
      help: "使用邮箱服务商提供的 SMTP 授权码，而不是网页登录密码",
    },
    { key: "from", label: "发件人", placeholder: "UPScout <alerts@example.com>" },
    {
      key: "to",
      label: "收件人",
      placeholder: "ops@example.com, oncall@example.com",
      help: "多个收件人用逗号或分号分隔",
    },
  ],
};

function defaultsFor(type: ChannelType): Record<string, string> {
  const fields: Record<string, string> = {};
  for (const f of TYPE_FIELDS[type]) fields[f.key] = "";
  if (type === "ntfy") fields.server = "https://ntfy.sh";
  if (type === "webhook") fields.method = "POST";
  if (type === "wecom_app") fields.touser = "@all";
  if (type === "bark") fields.server = "https://api.day.app";
  if (type === "smtp") {
    fields.port = "587";
    fields.encryption = "starttls";
  }
  return fields;
}

function configToFields(type: ChannelType, config: Record<string, unknown>): Record<string, string> {
  const out = defaultsFor(type);
  for (const f of TYPE_FIELDS[type]) {
    const value = config[f.key];
    if (value === undefined || value === null) continue;
    out[f.key] = typeof value === "object" ? JSON.stringify(value) : String(value);
  }
  return out;
}

interface ChannelFormDialogProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  channel: Channel | null;
}

export function ChannelFormDialog({ open, onOpenChange, channel }: ChannelFormDialogProps) {
  const qc = useQueryClient();
  const [name, setName] = useState("");
  const [type, setType] = useState<ChannelType>("ntfy");
  const [enabled, setEnabled] = useState(true);
  const [minLevel, setMinLevel] = useState<Level>("info");
  const [cooldown, setCooldown] = useState("300");
  const [fields, setFields] = useState<Record<string, string>>(() => defaultsFor("ntfy"));
  const [error, setError] = useState("");
  const [testResult, setTestResult] = useState<TestResult | null>(null);
  const [testing, setTesting] = useState(false);

  useEffect(() => {
    if (!open) return;
    const nextType = channel?.type ?? "ntfy";
    setType(nextType);
    setName(channel?.name ?? "");
    setEnabled(channel?.enabled ?? true);
    setMinLevel(channel?.min_level ?? "info");
    setCooldown(String(channel?.cooldown ?? 300));
    setFields(channel ? configToFields(nextType, channel.config) : defaultsFor(nextType));
    setError("");
    setTestResult(null);
    setTesting(false);
  }, [open, channel]);

  function changeType(next: ChannelType) {
    setType(next);
    setFields(defaultsFor(next));
    setTestResult(null);
    setError("");
  }

  function buildConfig(): Record<string, unknown> {
    const cfg: Record<string, unknown> = {};
    for (const f of TYPE_FIELDS[type]) {
      const raw = (fields[f.key] ?? "").trim();
      if (!raw) continue;
      if (f.kind === "number") {
        const n = Number(raw);
        if (!Number.isFinite(n)) throw new Error(`${f.label}必须是数字`);
        cfg[f.key] = n;
      } else if (f.key === "headers") {
        try {
          cfg.headers = JSON.parse(raw);
        } catch {
          throw new Error("自定义请求头必须是合法 JSON");
        }
      } else {
        cfg[f.key] = raw;
      }
    }
    return cfg;
  }

  const mutation = useMutation({
    mutationFn: (body: ChannelInput) =>
      channel ? api.updateChannel(channel.id, body) : api.createChannel(body),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["channels"] });
      toast.success(channel ? "通知渠道已更新" : "通知渠道已添加");
      onOpenChange(false);
    },
    onError: (err) => setError(err instanceof ApiError ? err.message : "保存失败，请稍后重试"),
  });

  function onSubmit(e: FormEvent) {
    e.preventDefault();
    setError("");
    if (!name.trim()) return setError("请填写渠道名称");
    const cooldownNum = Number(cooldown);
    if (!Number.isInteger(cooldownNum) || cooldownNum < 0 || cooldownNum > 86400) {
      return setError("冷却时间需为 0-86400 之间的整数秒");
    }
    let config: Record<string, unknown>;
    try {
      config = buildConfig();
    } catch (err) {
      return setError(err instanceof Error ? err.message : "配置格式错误");
    }
    mutation.mutate({
      name: name.trim(),
      type,
      config,
      enabled,
      min_level: minLevel,
      cooldown: cooldownNum,
    });
  }

  async function handleTest() {
    setTestResult(null);
    setError("");
    let config: Record<string, unknown>;
    try {
      config = buildConfig();
    } catch (err) {
      setError(err instanceof Error ? err.message : "配置格式错误");
      return;
    }
    setTesting(true);
    try {
      const masked = Object.values(fields).some((v) => v.includes("****"));
      const result = await api.testChannel(
        channel && masked
          ? { id: channel.id }
          : { name: name.trim() || channelTypeLabels[type], type, config },
      );
      setTestResult(result);
      if (result.ok) {
        toast.success(`测试通知已发送 · ${result.latency_ms} ms`);
      } else {
        toast.error("测试通知发送失败", { description: result.error });
      }
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "测试失败，请检查网络");
    } finally {
      setTesting(false);
    }
  }

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-w-xl">
        <DialogHeader>
          <DialogTitle>{channel ? "编辑通知渠道" : "添加通知渠道"}</DialogTitle>
          <DialogDescription>{channelTypeDescriptions[type]}</DialogDescription>
        </DialogHeader>

        <form onSubmit={onSubmit} className="space-y-4">
          <div className="grid gap-3 sm:grid-cols-2">
            <div className="space-y-1.5">
              <Label htmlFor="channel-name">渠道名称</Label>
              <Input
                id="channel-name"
                placeholder="例如：运维告警群"
                value={name}
                onChange={(e) => setName(e.target.value)}
              />
            </div>
            <div className="space-y-1.5">
              <Label>渠道类型</Label>
              <Select value={type} onValueChange={(v) => changeType(v as ChannelType)}>
                <SelectTrigger>
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  {(Object.keys(channelTypeLabels) as ChannelType[]).map((t) => (
                    <SelectItem key={t} value={t}>
                      {channelTypeLabels[t]}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </div>
          </div>

          {TYPE_FIELDS[type].map((f) => (
            <div key={f.key} className="space-y-1.5">
              <Label htmlFor={`channel-field-${f.key}`}>{f.label}</Label>
              {f.options ? (
                <Select
                  value={fields[f.key] || f.options[0].value}
                  onValueChange={(v) => setFields((prev) => ({ ...prev, [f.key]: v }))}
                >
                  <SelectTrigger>
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    {f.options.map((opt) => (
                      <SelectItem key={opt.value} value={opt.value}>
                        {opt.label}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              ) : f.textarea ? (
                <Textarea
                  id={`channel-field-${f.key}`}
                  className="font-mono text-xs"
                  placeholder={f.placeholder}
                  value={fields[f.key] ?? ""}
                  onChange={(e) => setFields((prev) => ({ ...prev, [f.key]: e.target.value }))}
                />
              ) : (
                <Input
                  id={`channel-field-${f.key}`}
                  type={f.kind === "number" ? "number" : "text"}
                  autoComplete="off"
                  className={cn(f.secret && "font-mono")}
                  placeholder={f.placeholder}
                  value={fields[f.key] ?? ""}
                  onChange={(e) => setFields((prev) => ({ ...prev, [f.key]: e.target.value }))}
                />
              )}
              {f.help ? <p className="text-[11px] leading-relaxed text-muted-foreground">{f.help}</p> : null}
            </div>
          ))}

          <div className="grid gap-3 sm:grid-cols-2">
            <div className="space-y-1.5">
              <Label>最低通知级别</Label>
              <Select value={minLevel} onValueChange={(v) => setMinLevel(v as Level)}>
                <SelectTrigger>
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="info">信息及以上</SelectItem>
                  <SelectItem value="warning">警告及以上</SelectItem>
                  <SelectItem value="critical">仅严重</SelectItem>
                </SelectContent>
              </Select>
            </div>
            <div className="space-y-1.5">
              <Label htmlFor="channel-cooldown">冷却时间（秒）</Label>
              <Input
                id="channel-cooldown"
                type="number"
                min={0}
                max={86400}
                value={cooldown}
                onChange={(e) => setCooldown(e.target.value)}
              />
              <p className="text-[11px] text-muted-foreground">严重事件不受冷却限制；0 表示关闭冷却</p>
            </div>
          </div>

          <div className="flex items-center justify-between rounded-lg border border-input bg-card px-3 py-2">
            <div>
              <div className="text-sm font-medium">启用渠道</div>
              <div className="text-[11px] text-muted-foreground">关闭后不会接收任何事件通知</div>
            </div>
            <Switch checked={enabled} onCheckedChange={setEnabled} />
          </div>

          {error ? (
            <div className="rounded-lg border border-destructive/25 bg-destructive/10 px-3 py-2 text-xs text-destructive">
              {error}
            </div>
          ) : null}

          {testResult ? (
            <div
              className={cn(
                "rounded-lg border px-3 py-2 text-xs",
                testResult.ok
                  ? "border-success/25 bg-success/10 text-success"
                  : "border-destructive/25 bg-destructive/10 text-destructive",
              )}
            >
              <p className="font-medium">
                {testResult.ok
                  ? `发送成功${testResult.status ? ` · HTTP ${testResult.status}` : ""} · ${testResult.latency_ms} ms`
                  : `发送失败 · ${testResult.error ?? "未知错误"}`}
              </p>
              {testResult.response ? (
                <p className="mt-1 line-clamp-3 break-all font-mono opacity-80">{testResult.response}</p>
              ) : null}
            </div>
          ) : null}

          <DialogFooter className="sm:justify-between">
            <Button type="button" variant="outline" onClick={handleTest} disabled={testing || mutation.isPending}>
              {testing ? <Loader2 className="animate-spin" /> : <Send />}
              {testing ? "正在测试…" : "测试通知"}
            </Button>
            <div className="flex flex-col-reverse gap-2 sm:flex-row">
              <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
                取消
              </Button>
              <Button type="submit" disabled={mutation.isPending || testing}>
                {mutation.isPending ? <Loader2 className="animate-spin" /> : null}
                {channel ? "保存修改" : "添加渠道"}
              </Button>
            </div>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}
