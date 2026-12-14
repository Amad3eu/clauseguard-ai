import type { Risk } from "@/lib/api";
import { riskClass, riskLabel } from "@/lib/format";

export function RiskBadge({ risk }: { risk: Risk | "" }) {
  if (!risk) return <span className="text-xs text-zinc-400">pendente</span>;
  return (
    <span className={`inline-flex items-center rounded-md px-2 py-0.5 text-xs font-medium ring-1 ring-inset ${riskClass[risk]}`}>
      Risco {riskLabel[risk].toLowerCase()}
    </span>
  );
}
