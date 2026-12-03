import { useQuery } from "@tanstack/react-query";
import { Activity, Copy, ExternalLink, Github, RefreshCw, Server, Sparkles } from "lucide-react";
import { toast } from "sonner";
import { api, ApiError } from "@/lib/api";
import { copyToClipboard } from "@/lib/clipboard";
import { formatVersion } from "@/lib/format";
import { cn } from "@/lib/utils";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Logo } from "@/components/logo";
import { EmptyState } from "@/components/empty-state";

const sectionStyles: Record<string, string> = {
  新增: "border-success/25 bg-success/10 text-success",
  变更: "border-primary/25 bg-primary/10 text-primary",
  修复: "border-warning/25 bg-warning/10 text-warning",
  移除: "border-destructive/25 bg-destructive/10 text-destructive",
  安全: "border-destructive/25 bg-destructive/10 text-destructive",
};

async function copyText(text: string) {
  if (await copyToClipboard(text)) {
    toast.success("已复制到剪贴板");
  } else {
    toast.error("复制失败，请手动选择复制");
  }
}

function Info({ label, value, mono }: { label: string; value: string; mono?: boolean }) {
  return (
    <div className="rounded-lg bg-muted/50 px-3 py-2">
      <div className="text-[11px] text-muted-foreground">{label}</div>
      <div className={cn("mt-0.5 truncate text-sm font-medium", mono && "font-mono")}>{value || "—"}</div>
    </div>
  );
}

export default function AboutPage() {
  const query = useQuery({ queryKey: ["meta"], queryFn: api.meta, staleTime: 10 * 60_000 });
  const meta = query.data;
  const releases = meta?.changelog ?? [];

  if (query.isLoading) {
    return (
      <div className="space-y-4">
        <div className="h-24 animate-pulse rounded-xl border bg-card" />
        <div className="h-48 animate-pulse rounded-xl border bg-card" />
      </div>
    );
  }

  if (query.isError || !meta) {
    return (
      <EmptyState
        icon={RefreshCw}
        title="读取版本信息失败"
        description={query.error instanceof ApiError ? query.error.message : "请稍后重试"}
        action={
          <Button variant="outline" size="sm" onClick={() => query.refetch()}>
            重试
          </Button>
        }
      />
    );
  }

  return (
    <div className="space-y-5">
      <Card>
        <CardContent className="flex flex-col items-start gap-4 p-5 sm:flex-row sm:items-center sm:justify-between">
          <div className="flex items-center gap-4">
            <Logo subtitle={false} />
            <div className="hidden h-10 w-px bg-border sm:block" />
            <div>
              <div className="flex flex-wrap items-center gap-2">
                <h1 className="text-lg font-bold tracking-tight">UPS 哨兵</h1>
                <Badge variant="outline" className="font-mono text-[10px]">
                  {formatVersion(meta.version)}
                </Badge>
              </div>
              <p className="mt-1 text-xs leading-relaxed text-muted-foreground">
                多节点 UPS 实时监控 · 历史曲线 · 事件通知
              </p>
            </div>
          </div>
          <Button variant="outline" size="sm" asChild>
            <a href={meta.repository} target="_blank" rel="noreferrer">
              <Github />
              GitHub
              <ExternalLink className="size-3.5 opacity-60" />
            </a>
          </Button>
        </CardContent>
      </Card>

      <div className="grid gap-4 lg:grid-cols-2">
        <Card>
          <CardHeader className="p-4 pb-2">
            <CardTitle className="flex items-center gap-2 text-sm">
              <Sparkles className="size-4 text-primary" />
              版本信息
            </CardTitle>
          </CardHeader>
          <CardContent className="grid grid-cols-2 gap-2 p-4 pt-2">
            <Info label="版本" value={formatVersion(meta.version)} mono />
            <Info label="提交" value={meta.commit} mono />
            <Info label="构建时间" value={meta.build_date} mono />
            <Info label="作者" value={meta.author} />
          </CardContent>
        </Card>

        <Card>
          <CardHeader className="p-4 pb-2">
            <CardTitle className="flex items-center gap-2 text-sm">
              <Server className="size-4 text-primary" />
              接口
            </CardTitle>
          </CardHeader>
          <CardContent className="space-y-2 p-4 pt-2">
            <div className="flex items-center justify-between gap-2 rounded-lg border px-3 py-2">
              <div className="min-w-0">
                <div className="text-[11px] text-muted-foreground">REST API</div>
                <code className="text-xs font-medium">/api/v1</code>
              </div>
              <Button
                variant="ghost"
                size="icon-sm"
                onClick={() => copyText(`${window.location.origin}/api/v1`)}
                aria-label="复制 API 地址"
              >
                <Copy />
              </Button>
            </div>
            <div className="flex items-center justify-between gap-2 rounded-lg border px-3 py-2">
              <div className="min-w-0">
                <div className="flex items-center gap-1 text-[11px] text-muted-foreground">
                  <Activity className="size-3" />
                  Prometheus 指标
                </div>
                <code className="text-xs font-medium">/metrics</code>
              </div>
              <Button
                variant="ghost"
                size="icon-sm"
                onClick={() => copyText(`${window.location.origin}/metrics`)}
                aria-label="复制指标地址"
              >
                <Copy />
              </Button>
            </div>
          </CardContent>
        </Card>
      </div>

      <Card>
        <CardHeader className="p-4 pb-2">
          <CardTitle className="text-sm">更新日志</CardTitle>
        </CardHeader>
        <CardContent className="p-4 pt-3">
          {releases.length === 0 ? (
            <p className="py-6 text-center text-xs text-muted-foreground">暂无更新记录</p>
          ) : (
            <div className="ml-1 border-l pl-5">
              {releases.map((release) => (
                <div key={`${release.version}-${release.date}`} className="relative pb-6 last:pb-0">
                  <span className="absolute -left-[25px] top-1.5 size-2.5 rounded-full border-2 border-background bg-primary" />
                  <div className="flex flex-wrap items-center gap-2">
                    <span className="text-sm font-semibold">{formatVersion(release.version)}</span>
                    {release.date ? (
                      <span className="text-[11px] tabular-nums text-muted-foreground">{release.date}</span>
                    ) : null}
                  </div>
                  <div className="mt-2 space-y-3">
                    {release.sections.map((section) => (
                      <div key={section.type}>
                        <Badge
                          variant="outline"
                          className={cn("px-1.5 text-[10px]", sectionStyles[section.type])}
                        >
                          {section.type}
                        </Badge>
                        <ul className="mt-1.5 space-y-1">
                          {section.items.map((item, index) => (
                            <li
                              key={index}
                              className="flex gap-2 text-xs leading-relaxed text-muted-foreground"
                            >
                              <span className="mt-[7px] size-1 shrink-0 rounded-full bg-muted-foreground/50" />
                              <span>{item}</span>
                            </li>
                          ))}
                        </ul>
                      </div>
                    ))}
                  </div>
                </div>
              ))}
            </div>
          )}
        </CardContent>
      </Card>

      <p className="pb-2 text-center text-[11px] text-muted-foreground">
        UPScout · UPS 哨兵 · {meta.author} · MIT License
      </p>
    </div>
  );
}
