import { Zap } from "lucide-react";
import { cn } from "@/lib/utils";

export function Logo({ className, subtitle = true }: { className?: string; subtitle?: boolean }) {
  return (
    <div className={cn("flex items-center gap-2.5", className)}>
      <div className="flex size-9 shrink-0 items-center justify-center rounded-xl bg-primary text-primary-foreground shadow-sm">
        <Zap className="size-5" strokeWidth={2.2} />
      </div>
      <div className="leading-tight">
        <div className="text-[15px] font-bold tracking-tight">UPScout</div>
        {subtitle ? <div className="text-[11px] text-muted-foreground">UPS 哨兵</div> : null}
      </div>
    </div>
  );
}
