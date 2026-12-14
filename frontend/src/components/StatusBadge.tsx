import type { Status } from "@/lib/api";
import { statusLabel } from "@/lib/format";

const tone: Partial<Record<Status, string>> = {
  awaiting_approval: "bg-indigo-50 text-indigo-800 ring-indigo-600/20",
  approved: "bg-emerald-50 text-emerald-800 ring-emerald-600/20",
  rejected: "bg-rose-50 text-rose-800 ring-rose-600/20",
  failed: "bg-rose-50 text-rose-800 ring-rose-600/20",
};

export function StatusBadge({ status }: { status: Status }) {
  const cls = tone[status] ?? "bg-zinc-100 text-zinc-700 ring-zinc-500/20";
  return (
    <span className={`inline-flex items-center gap-1.5 rounded-md px-2 py-0.5 text-xs font-medium ring-1 ring-inset ${cls}`}>
      {!tone[status] && <span className="size-1.5 animate-pulse rounded-full bg-zinc-500" aria-hidden />}
      {statusLabel[status]}
    </span>
  );
}
