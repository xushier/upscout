import { cn } from "@/lib/utils";
import { linkStateMeta, statusMeta } from "@/lib/format";
import type { UpsStatus } from "@/lib/types";

export function StatusBadge({ status, className }: { status: UpsStatus; className?: string }) {
  const meta = statusMeta[status] ?? statusMeta.UNKNOWN;
  return (
    <span
      className={cn(
        "inline-flex items-center gap-1.5 rounded-full border px-2.5 py-0.5 text-xs font-semibold whitespace-nowrap",
        meta.badge,
        className,
      )}
    >
      <span className={cn("size-1.5 rounded-full", meta.dot)} />
      {meta.label}
    </span>
  );
}

export function LinkBadge({ state, hint }: { state?: string | null; hint?: string }) {
  if (!state && !hint) return null;
  if (hint) {
    return (
      <span className="inline-flex items-center gap-1 rounded-full border border-warning/25 bg-warning/12 px-2.5 py-0.5 text-xs font-medium text-warning whitespace-nowrap">
        {hint}
      </span>
    );
  }
  const meta = state ? linkStateMeta[state] : undefined;
  if (!meta) return null;
  return (
    <span className={cn("inline-flex items-center rounded-full border px-2.5 py-0.5 text-xs font-medium whitespace-nowrap", meta.badge)}>
      {meta.label}
    </span>
  );
}
