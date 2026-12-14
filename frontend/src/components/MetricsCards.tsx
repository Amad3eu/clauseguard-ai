import type { Metrics } from "@/lib/api";
import { routeLabel, usd } from "@/lib/format";

function Card({ label, value, detail }: { label: string; value: string; detail?: string }) {
  return (
    <div className="rounded-xl border border-zinc-200 bg-white p-4">
      <p className="text-xs font-medium text-zinc-500">{label}</p>
      <p className="mt-1 text-2xl font-semibold tabular-nums text-zinc-900">{value}</p>
      {detail && <p className="mt-1 text-xs text-zinc-500">{detail}</p>}
    </div>
  );
}

export function MetricsCards({ m }: { m: Metrics | null }) {
  if (!m) return <div className="h-28 animate-pulse rounded-xl bg-zinc-100" />;
  const routes = ["specialist", "reasoning", "cache"];
  return (
    <section aria-label="Métricas FinOps" className="space-y-3">
      <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
        <Card label="Custo real dos modelos" value={usd(m.cost_usd)} detail={`${(m.input_tokens + m.output_tokens).toLocaleString("pt-BR")} tokens`} />
        <Card label="Se tudo fosse para o raciocínio" value={usd(m.baseline_usd)} />
        <Card label="Economia do roteamento" value={`${m.savings_pct.toFixed(1)}%`} detail="especialista + cache semântico" />
        <Card label="Aguardando aprovação" value={String(m.pending_approvals)} detail={`${m.contracts} documento(s) no total`} />
      </div>
      <div className="rounded-xl border border-zinc-200 bg-white p-4">
        <p className="text-xs font-medium text-zinc-500">Para onde foram as {m.clauses} cláusula(s)</p>
        <div className="mt-3 flex h-3 overflow-hidden rounded-full bg-zinc-100">
          {routes.map((r) => (
            <div
              key={r}
              className={r === "specialist" ? "bg-zinc-800" : r === "reasoning" ? "bg-indigo-500" : "bg-emerald-500"}
              style={{ width: m.clauses ? `${((m.by_route[r] ?? 0) / m.clauses) * 100}%` : 0 }}
            />
          ))}
        </div>
        <ul className="mt-3 flex flex-wrap gap-x-6 gap-y-1 text-xs text-zinc-600">
          {routes.map((r) => (
            <li key={r} className="flex items-center gap-2">
              <span className={`size-2 rounded-full ${r === "specialist" ? "bg-zinc-800" : r === "reasoning" ? "bg-indigo-500" : "bg-emerald-500"}`} />
              {routeLabel[r]}: <strong className="tabular-nums">{m.by_route[r] ?? 0}</strong>
              {m.avg_latency_ms[r] !== undefined && <span className="text-zinc-400">· {m.avg_latency_ms[r]} ms em média</span>}
            </li>
          ))}
        </ul>
      </div>
    </section>
  );
}
