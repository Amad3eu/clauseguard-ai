"use client";

import { api } from "@/lib/api";
import { ContractList } from "./ContractList";
import { MetricsCards } from "./MetricsCards";
import { UploadPanel } from "./UploadPanel";
import { usePolling } from "./usePolling";

export function Dashboard() {
  const metrics = usePolling(api.metrics);
  const contracts = usePolling(api.list);
  const offline = metrics.error || contracts.error;

  return (
    <div className="space-y-6">
      {offline && (
        <p role="alert" className="rounded-lg bg-rose-50 px-4 py-3 text-sm text-rose-800">
          API fora do ar ({offline}). Suba o backend com <code>cd backend &amp;&amp; go run ./cmd/api</code>.
        </p>
      )}
      <MetricsCards m={metrics.data} />
      <div className="grid gap-6 lg:grid-cols-[1fr_1fr]">
        <UploadPanel />
        <section className="space-y-3">
          <h2 className="text-sm font-semibold text-zinc-900">Documentos</h2>
          <ContractList contracts={contracts.data} empty="Nenhum documento ainda. Escolha um exemplo ao lado." />
        </section>
      </div>
    </div>
  );
}
