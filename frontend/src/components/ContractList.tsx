import Link from "next/link";
import type { Contract } from "@/lib/api";
import { StatusBadge } from "./StatusBadge";

export function ContractList({ contracts, empty }: { contracts: Contract[] | null; empty: string }) {
  if (!contracts) return <div className="h-24 animate-pulse rounded-xl bg-zinc-100" />;
  if (contracts.length === 0) return <p className="rounded-xl border border-dashed border-zinc-300 p-6 text-center text-sm text-zinc-500">{empty}</p>;
  return (
    <ul className="divide-y divide-zinc-200 overflow-hidden rounded-xl border border-zinc-200 bg-white">
      {contracts.map((c) => {
        const high = c.clauses?.filter((cl) => cl.risk === "high").length ?? 0;
        return (
          <li key={c.id}>
            <Link href={`/contracts/${c.id}`} className="flex items-center justify-between gap-4 px-4 py-3 transition-colors hover:bg-zinc-50">
              <div className="min-w-0">
                <p className="truncate text-sm font-medium text-zinc-900">{c.title}</p>
                <p className="text-xs text-zinc-500">
                  {new Date(c.created_at).toLocaleString("pt-BR")} · {c.clauses?.length ?? 0} cláusula(s)
                  {high > 0 && <span className="text-rose-700"> · {high} de alto risco</span>}
                </p>
              </div>
              <StatusBadge status={c.status} />
            </Link>
          </li>
        );
      })}
    </ul>
  );
}
