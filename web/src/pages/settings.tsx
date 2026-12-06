import { useEffect, useState, type FormEvent, type ReactNode } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  Check,
  Copy,
  KeyRound,
  Loader2,
  Monitor,
  Moon,
  Plus,
  RefreshCw,
  Sun,
  Trash2,
  UserRound,
} from "lucide-react";
import { toast } from "sonner";
import { api, ApiError } from "@/lib/api";
import { useAuth } from "@/lib/auth";
import { copyToClipboard } from "@/lib/clipboard";
import { themeColors, useTheme, type ThemeColor, type ThemeMode } from "@/lib/theme";
import type { ApiToken, Settings } from "@/lib/types";
import { formatDateTime, relativeTime } from "@/lib/format";
import { cn } from "@/lib/utils";
import { Button } from "@/components/ui/button";
import {
  Card,
  CardContent,
  CardDescription,
  CardFooter,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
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
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { Switch } from "@/components/ui/switch";
import { EmptyState } from "@/components/empty-state";
import { ConfirmDialog } from "@/components/confirm-dialog";
import { AlertRulesCard } from "@/components/alert-rules";

function Section({
  title,
  description,
  children,
  footer,
}: {
  title: string;
  description?: string;
  children: ReactNode;
  footer?: ReactNode;
}) {
  return (
    <Card>
      <CardHeader>
        <CardTitle className="text-base">{title}</CardTitle>
        {description ? <CardDescription>{description}</CardDescription> : null}
      </CardHeader>
      <CardContent className="space-y-4">{children}</CardContent>
      {footer ? <CardFooter className="justify-end gap-2 border-t px-5 py-3">{footer}</CardFooter> : null}
    </Card>
  );
}

function NumberField({
  id,
  label,
  unit,
  hint,
  value,
  onChange,
  min,
  max,
  step = 1,
}: {
  id: string;
  label: string;
  unit?: string;
  hint?: string;
  value: string;
  onChange: (value: string) => void;
  min: number;
  max: number;
  step?: number;
}) {
  return (
    <div className="space-y-1.5">
      <Label htmlFor={id}>
        {label}
        {unit ? <span className="ml-1 text-[11px] font-normal text-muted-foreground">({unit})</span> : null}
      </Label>
      <Input
        id={id}
        type="number"
        min={min}
        max={max}
        step={step}
        value={value}
        onChange={(e) => onChange(e.target.value)}
      />
      {hint ? <p className="text-[11px] leading-relaxed text-muted-foreground">{hint}</p> : null}
    </div>
  );
}

const MODE_OPTIONS: { value: ThemeMode; label: string; icon: typeof Sun }[] = [
  { value: "light", label: "浅色", icon: Sun },
  { value: "dark", label: "深色", icon: Moon },
  { value: "system", label: "跟随系统", icon: Monitor },
];

async function copyText(text: string) {
  if (await copyToClipboard(text)) {
    toast.success("已复制到剪贴板");
  } else {
    toast.error("复制失败，请手动选择复制");
  }
}

export default function SettingsPage() {
  const qc = useQueryClient();
  const { user, refresh } = useAuth();
  const { mode, theme, setMode, setTheme } = useTheme();

  const settingsQuery = useQuery({ queryKey: ["settings"], queryFn: api.settings });
  const tokensQuery = useQuery({ queryKey: ["tokens"], queryFn: api.tokens });

  const [collect, setCollect] = useState({ interval: "", timeout: "", fail: "" });
  const [alert, setAlert] = useState({ battery: "", runtime: "", age: "" });
  const [retain, setRetain] = useState({ sample: "", agg: "" });
  const [digest, setDigest] = useState({ enabled: false, hour: "8" });

  const [account, setAccount] = useState({
    username: "",
    current: "",
    next: "",
    confirm: "",
  });

  const [tokenDialogOpen, setTokenDialogOpen] = useState(false);
  const [tokenName, setTokenName] = useState("");
  const [newToken, setNewToken] = useState<{ name: string; token: string } | null>(null);
  const [deletingToken, setDeletingToken] = useState<ApiToken | null>(null);

  useEffect(() => {
    const s = settingsQuery.data;
    if (!s) return;
    setCollect({
      interval: String(s["collect.interval"]),
      timeout: String(s["collect.timeout"]),
      fail: String(s["collect.fail_threshold"]),
    });
    setAlert({
      battery: String(s["alert.battery_low"]),
      runtime: String(s["alert.runtime_low"]),
      age: String(s["alert.battery_age_months"]),
    });
    setRetain({
      sample: String(s["retain.sample_days"]),
      agg: String(s["retain.agg_days"]),
    });
    setDigest({
      enabled: s["notify.digest_enabled"],
      hour: String(s["notify.digest_hour"]),
    });
  }, [settingsQuery.data]);

  useEffect(() => {
    if (user) setAccount((prev) => ({ ...prev, username: user.username }));
  }, [user]);

  const saveMutation = useMutation({
    mutationFn: (patch: Partial<Settings>) => api.updateSettings(patch),
    onSuccess: (data) => {
      qc.setQueryData(["settings"], data);
      toast.success("设置已保存");
    },
    onError: (err) => toast.error(err instanceof ApiError ? err.message : "保存失败"),
  });

  const appearanceMutation = useMutation({
    mutationFn: (patch: Partial<Settings>) => api.updateSettings(patch),
    onSuccess: (data) => qc.setQueryData(["settings"], data),
    onError: (err) => toast.error(err instanceof ApiError ? err.message : "保存外观设置失败"),
  });

  const accountMutation = useMutation({
    mutationFn: api.updateAccount,
    onSuccess: async (res) => {
      toast.success("账号信息已更新");
      qc.setQueryData(["auth", "me"], (old: unknown) =>
        old && typeof old === "object" ? { ...(old as object), username: res.username } : old,
      );
      setAccount((prev) => ({ ...prev, current: "", next: "", confirm: "" }));
      await refresh();
    },
    onError: (err) => toast.error(err instanceof ApiError ? err.message : "更新账号失败"),
  });

  const createTokenMutation = useMutation({
    mutationFn: (name: string) => api.createToken(name),
    onSuccess: (res) => {
      setNewToken({ name: res.name, token: res.token });
      setTokenDialogOpen(false);
      setTokenName("");
      qc.invalidateQueries({ queryKey: ["tokens"] });
    },
    onError: (err) => toast.error(err instanceof ApiError ? err.message : "创建 Token 失败"),
  });

  const deleteTokenMutation = useMutation({
    mutationFn: (id: number) => api.deleteToken(id),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["tokens"] });
      toast.success("Token 已删除");
      setDeletingToken(null);
    },
    onError: (err) => toast.error(err instanceof ApiError ? err.message : "删除 Token 失败"),
  });

  function chooseMode(next: ThemeMode) {
    setMode(next);
    appearanceMutation.mutate({ "appearance.mode": next });
  }

  function chooseTheme(next: ThemeColor) {
    setTheme(next);
    appearanceMutation.mutate({ "appearance.theme": next });
  }

  function saveCollect() {
    const interval = Number(collect.interval);
    const timeout = Number(collect.timeout);
    const fail = Number(collect.fail);
    if (!Number.isInteger(interval) || interval < 5 || interval > 3600) {
      return toast.error("采集间隔需在 5-3600 秒之间");
    }
    if (!Number.isInteger(timeout) || timeout < 1 || timeout > 30) {
      return toast.error("采集超时需在 1-30 秒之间");
    }
    if (!Number.isInteger(fail) || fail < 1 || fail > 10) {
      return toast.error("失败阈值需在 1-10 次之间");
    }
    saveMutation.mutate({
      "collect.interval": interval,
      "collect.timeout": timeout,
      "collect.fail_threshold": fail,
    });
  }

  function saveAlert() {
    const battery = Number(alert.battery);
    const runtime = Number(alert.runtime);
    const age = Number(alert.age);
    if (Number.isNaN(battery) || battery < 0 || battery > 100) {
      return toast.error("低电量阈值需在 0-100% 之间");
    }
    if (Number.isNaN(runtime) || runtime < 0 || runtime > 600) {
      return toast.error("剩余时间阈值需在 0-600 分钟之间");
    }
    if (!Number.isInteger(age) || age < 1 || age > 240) {
      return toast.error("电池提醒月龄需在 1-240 月之间");
    }
    saveMutation.mutate({
      "alert.battery_low": battery,
      "alert.runtime_low": runtime,
      "alert.battery_age_months": age,
    });
  }

  function saveRetain() {
    const sample = Number(retain.sample);
    const agg = Number(retain.agg);
    if (!Number.isInteger(sample) || sample < 1 || sample > 3650) {
      return toast.error("原始数据保留需在 1-3650 天之间");
    }
    if (!Number.isInteger(agg) || agg < 1 || agg > 3650) {
      return toast.error("聚合数据保留需在 1-3650 天之间");
    }
    saveMutation.mutate({ "retain.sample_days": sample, "retain.agg_days": agg });
  }

  function saveDigest() {
    const hour = Number(digest.hour);
    if (!Number.isInteger(hour) || hour < 0 || hour > 23) {
      return toast.error("发送时间需在 0-23 点之间");
    }
    saveMutation.mutate({
      "notify.digest_enabled": digest.enabled,
      "notify.digest_hour": hour,
    });
  }

  function onAccountSubmit(e: FormEvent) {
    e.preventDefault();
    if (!account.username.trim()) return toast.error("用户名不能为空");
    if (!account.current) return toast.error("请输入当前密码");
    if (account.next && account.next.length < 8) return toast.error("新密码至少 8 位");
    if (account.next !== account.confirm) return toast.error("两次输入的新密码不一致");
    accountMutation.mutate({
      username: account.username.trim(),
      current_password: account.current,
      new_password: account.next,
    });
  }

  if (settingsQuery.isLoading) {
    return (
      <div className="space-y-4">
        <div className="h-8 w-24 animate-pulse rounded-lg bg-muted" />
        {[0, 1, 2].map((i) => (
          <div key={i} className="h-48 animate-pulse rounded-xl border bg-card" />
        ))}
      </div>
    );
  }

  if (settingsQuery.isError) {
    return (
      <EmptyState
        icon={RefreshCw}
        title="读取设置失败"
        description={settingsQuery.error instanceof ApiError ? settingsQuery.error.message : "请稍后重试"}
        action={
          <Button variant="outline" size="sm" onClick={() => settingsQuery.refetch()}>
            重试
          </Button>
        }
      />
    );
  }

  const tokens = tokensQuery.data?.items ?? [];

  return (
    <div className="space-y-5">
      <div>
        <h1 className="text-xl font-bold tracking-tight md:text-2xl">设置</h1>
        <p className="mt-1 text-xs text-muted-foreground md:text-sm">
          外观、采集参数、告警阈值、巡检摘要与账号安全
        </p>
      </div>

      <Section title="外观" description="主题模式与主题色会同步保存到服务端">
        <div className="space-y-2">
          <Label>主题模式</Label>
          <div className="grid max-w-md grid-cols-3 gap-2">
            {MODE_OPTIONS.map((opt) => (
              <button
                key={opt.value}
                type="button"
                onClick={() => chooseMode(opt.value)}
                className={cn(
                  "flex items-center justify-center gap-2 rounded-lg border px-3 py-2.5 text-sm transition-colors",
                  mode === opt.value
                    ? "border-primary bg-primary/5 font-medium text-primary"
                    : "text-muted-foreground hover:bg-accent hover:text-foreground",
                )}
              >
                <opt.icon className="size-4" />
                {opt.label}
              </button>
            ))}
          </div>
        </div>

        <div className="space-y-2">
          <Label>主题色</Label>
          <div className="flex flex-wrap gap-2">
            {themeColors.map((t) => (
              <button
                key={t.value}
                type="button"
                onClick={() => chooseTheme(t.value)}
                className={cn(
                  "flex items-center gap-2 rounded-lg border px-3 py-2 text-xs transition-colors",
                  theme === t.value
                    ? "border-primary bg-primary/5 font-medium"
                    : "text-muted-foreground hover:bg-accent hover:text-foreground",
                )}
              >
                <span className="size-4 rounded-full" style={{ background: t.preview }} />
                {t.label}
                {theme === t.value ? <Check className="size-3.5 text-primary" /> : null}
              </button>
            ))}
          </div>
        </div>
      </Section>

      <Section
        title="采集参数"
        description="修改后立即应用到所有采集任务"
        footer={
          <Button size="sm" onClick={saveCollect} disabled={saveMutation.isPending}>
            {saveMutation.isPending ? <Loader2 className="animate-spin" /> : null}
            保存采集设置
          </Button>
        }
      >
        <div className="grid gap-4 sm:grid-cols-3">
          <NumberField
            id="collect-interval"
            label="采集间隔"
            unit="秒"
            min={5}
            max={3600}
            value={collect.interval}
            onChange={(v) => setCollect((prev) => ({ ...prev, interval: v }))}
            hint="默认 10 秒"
          />
          <NumberField
            id="collect-timeout"
            label="连接超时"
            unit="秒"
            min={1}
            max={30}
            value={collect.timeout}
            onChange={(v) => setCollect((prev) => ({ ...prev, timeout: v }))}
            hint="默认 3 秒"
          />
          <NumberField
            id="collect-fail"
            label="失败阈值"
            unit="次"
            min={1}
            max={10}
            value={collect.fail}
            onChange={(v) => setCollect((prev) => ({ ...prev, fail: v }))}
            hint="连续失败达到阈值才判定为通信中断"
          />
        </div>
      </Section>

      <Section
        title="告警阈值"
        description="低电量判定与电池更换提醒；单台指标规则在 UPS 详情页添加，全局规则见下方"
        footer={
          <Button size="sm" onClick={saveAlert} disabled={saveMutation.isPending}>
            {saveMutation.isPending ? <Loader2 className="animate-spin" /> : null}
            保存告警阈值
          </Button>
        }
      >
        <div className="grid gap-4 sm:grid-cols-2">
          <NumberField
            id="alert-battery"
            label="低电量阈值"
            unit="%"
            min={0}
            max={100}
            step={0.5}
            value={alert.battery}
            onChange={(v) => setAlert((prev) => ({ ...prev, battery: v }))}
            hint="电池容量低于该值触发低电量"
          />
          <NumberField
            id="alert-runtime"
            label="剩余时间阈值"
            unit="分钟"
            min={0}
            max={600}
            step={0.5}
            value={alert.runtime}
            onChange={(v) => setAlert((prev) => ({ ...prev, runtime: v }))}
            hint="剩余续航低于该值触发低电量"
          />
          <NumberField
            id="alert-battery-age"
            label="电池更换提醒"
            unit="月"
            min={1}
            max={240}
            value={alert.age}
            onChange={(v) => setAlert((prev) => ({ ...prev, age: v }))}
            hint="电池使用超过该月龄时提醒更换，7 天内不重复"
          />
        </div>
      </Section>

      <AlertRulesCard
        upsId={0}
        title="全局告警规则"
        description="对所有 UPS 生效；单台 UPS 的专属规则仍在各自详情页管理"
        emptyHint="还没有全局规则。可添加例如「负载高于 80% 持续 60 秒」，对所有 UPS 生效。"
      />

      <Section
        title="数据保留"
        description="清理任务每小时执行一次"
        footer={
          <Button size="sm" onClick={saveRetain} disabled={saveMutation.isPending}>
            {saveMutation.isPending ? <Loader2 className="animate-spin" /> : null}
            保存保留策略
          </Button>
        }
      >
        <div className="grid gap-4 sm:grid-cols-2">
          <NumberField
            id="retain-sample"
            label="原始采样保留"
            unit="天"
            min={1}
            max={3650}
            value={retain.sample}
            onChange={(v) => setRetain((prev) => ({ ...prev, sample: v }))}
            hint="默认 7 天，用于 1 小时/24 小时曲线"
          />
          <NumberField
            id="retain-agg"
            label="聚合数据保留"
            unit="天"
            min={1}
            max={3650}
            value={retain.agg}
            onChange={(v) => setRetain((prev) => ({ ...prev, agg: v }))}
            hint="默认 365 天，用于 7 天/30 天/1 年曲线"
          />
        </div>
      </Section>

      <Section
        title="每日巡检摘要"
        description="每天定时汇总节点状态、近 24 小时事件与断电情况，推送到所有已启用的通知渠道"
        footer={
          <Button size="sm" onClick={saveDigest} disabled={saveMutation.isPending}>
            {saveMutation.isPending ? <Loader2 className="animate-spin" /> : null}
            保存摘要设置
          </Button>
        }
      >
        <div className="flex flex-wrap items-center justify-between gap-4 rounded-lg border p-3">
          <div>
            <p className="text-sm font-medium">启用每日摘要</p>
            <p className="mt-0.5 text-[11px] leading-relaxed text-muted-foreground">
              摘要会忽略渠道最低级别与冷却限制；没有异常时也会明确说明。
            </p>
          </div>
          <Switch
            checked={digest.enabled}
            onCheckedChange={(checked) => setDigest((prev) => ({ ...prev, enabled: checked }))}
            aria-label="启用每日巡检摘要"
          />
        </div>
        <div className="space-y-1.5">
          <Label htmlFor="digest-hour">发送时间</Label>
          <Select
            value={digest.hour}
            onValueChange={(value) => setDigest((prev) => ({ ...prev, hour: value }))}
          >
            <SelectTrigger id="digest-hour" className="max-w-40">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              {Array.from({ length: 24 }, (_, hour) => (
                <SelectItem key={hour} value={String(hour)}>
                  {String(hour).padStart(2, "0")}:00
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
          <p className="text-[11px] text-muted-foreground">
            按服务器本地时区判断，每天最多发送一次；未启用通知渠道时仅记录事件。
          </p>
        </div>
      </Section>

      <Section title="账号安全" description="修改管理员用户名或密码">
        <form onSubmit={onAccountSubmit} className="space-y-4">
          <div className="grid gap-4 sm:grid-cols-2">
            <div className="space-y-1.5">
              <Label htmlFor="account-username">用户名</Label>
              <Input
                id="account-username"
                autoComplete="username"
                value={account.username}
                onChange={(e) => setAccount((prev) => ({ ...prev, username: e.target.value }))}
              />
            </div>
            <div className="space-y-1.5">
              <Label htmlFor="account-current">当前密码</Label>
              <Input
                id="account-current"
                type="password"
                autoComplete="current-password"
                value={account.current}
                onChange={(e) => setAccount((prev) => ({ ...prev, current: e.target.value }))}
              />
            </div>
            <div className="space-y-1.5">
              <Label htmlFor="account-next">新密码（可选）</Label>
              <Input
                id="account-next"
                type="password"
                autoComplete="new-password"
                placeholder="留空表示不修改密码"
                value={account.next}
                onChange={(e) => setAccount((prev) => ({ ...prev, next: e.target.value }))}
              />
            </div>
            <div className="space-y-1.5">
              <Label htmlFor="account-confirm">确认新密码</Label>
              <Input
                id="account-confirm"
                type="password"
                autoComplete="new-password"
                value={account.confirm}
                onChange={(e) => setAccount((prev) => ({ ...prev, confirm: e.target.value }))}
              />
            </div>
          </div>
          <div className="flex justify-end">
            <Button type="submit" size="sm" disabled={accountMutation.isPending}>
              {accountMutation.isPending ? <Loader2 className="animate-spin" /> : <UserRound />}
              更新账号
            </Button>
          </div>
        </form>
      </Section>

      <Section
        title="API Token"
        description="供外部程序只读调用 REST API，请求头格式：Authorization: Bearer <token>"
        footer={
          <Button
            size="sm"
            variant="outline"
            onClick={() => {
              setTokenName("");
              setTokenDialogOpen(true);
            }}
          >
            <Plus />
            创建 Token
          </Button>
        }
      >
        {tokensQuery.isLoading ? (
          <div className="space-y-2">
            {[0, 1].map((i) => (
              <div key={i} className="h-10 animate-pulse rounded-lg bg-muted" />
            ))}
          </div>
        ) : tokens.length === 0 ? (
          <p className="py-4 text-center text-xs text-muted-foreground">
            还没有 API Token。创建后可用于脚本、首页大屏等外部调用。
          </p>
        ) : (
          <div className="divide-y">
            {tokens.map((token) => (
              <div key={token.id} className="flex items-center gap-3 py-3">
                <div className="flex size-9 shrink-0 items-center justify-center rounded-lg bg-muted text-muted-foreground">
                  <KeyRound className="size-4" />
                </div>
                <div className="min-w-0 flex-1">
                  <p className="truncate text-sm font-medium">{token.name}</p>
                  <p className="mt-0.5 text-[11px] text-muted-foreground">
                    创建于 {formatDateTime(token.created_at)} ·{" "}
                    {token.last_used_at ? `最近使用 ${relativeTime(token.last_used_at)}` : "从未使用"}
                  </p>
                </div>
                <Button
                  variant="ghost"
                  size="icon-sm"
                  className="text-muted-foreground hover:text-destructive"
                  onClick={() => setDeletingToken(token)}
                  aria-label="删除 Token"
                >
                  <Trash2 />
                </Button>
              </div>
            ))}
          </div>
        )}
      </Section>

      <Dialog open={tokenDialogOpen} onOpenChange={setTokenDialogOpen}>
        <DialogContent className="max-w-md">
          <DialogHeader>
            <DialogTitle>创建 API Token</DialogTitle>
            <DialogDescription>Token 只具备只读权限，可随时在此页面删除</DialogDescription>
          </DialogHeader>
          <div className="space-y-1.5">
            <Label htmlFor="token-name">名称</Label>
            <Input
              id="token-name"
              placeholder="例如：监控大屏"
              value={tokenName}
              onChange={(e) => setTokenName(e.target.value)}
              autoFocus
            />
          </div>
          <DialogFooter>
            <Button variant="outline" onClick={() => setTokenDialogOpen(false)}>
              取消
            </Button>
            <Button
              onClick={() => createTokenMutation.mutate(tokenName.trim())}
              disabled={!tokenName.trim() || createTokenMutation.isPending}
            >
              {createTokenMutation.isPending ? <Loader2 className="animate-spin" /> : null}
              创建
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <Dialog
        open={newToken !== null}
        onOpenChange={(open) => {
          if (!open) setNewToken(null);
        }}
      >
        <DialogContent className="max-w-lg">
          <DialogHeader>
            <DialogTitle>Token 创建成功</DialogTitle>
            <DialogDescription>
              请立即复制并妥善保存「{newToken?.name}」的 Token，关闭后将无法再次查看。
            </DialogDescription>
          </DialogHeader>
          <div className="rounded-lg border bg-muted/50 p-3">
            <code className="block break-all font-mono text-xs leading-relaxed">{newToken?.token}</code>
          </div>
          <DialogFooter>
            <Button variant="outline" onClick={() => copyText(newToken?.token ?? "")}>
              <Copy />
              复制 Token
            </Button>
            <Button onClick={() => setNewToken(null)}>我已保存</Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <ConfirmDialog
        open={deletingToken !== null}
        onOpenChange={(open) => {
          if (!open) setDeletingToken(null);
        }}
        title={`删除 Token「${deletingToken?.name ?? ""}」？`}
        description="删除后使用该 Token 的外部程序将立即无法访问 API。"
        confirmText="删除"
        destructive
        loading={deleteTokenMutation.isPending}
        onConfirm={() => {
          if (deletingToken) deleteTokenMutation.mutate(deletingToken.id);
        }}
      />
    </div>
  );
}
