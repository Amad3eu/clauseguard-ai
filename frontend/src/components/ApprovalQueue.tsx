"use client";

import { api } from "@/lib/api";
import { ContractList } from "./ContractList";
import { usePolling } from "./usePolling";

export function ApprovalQueue() {
  const { data, error } = usePolling(api.list);
  const pending = data?.filter((c) => c.status === "awaiting_approval") ?? null;
  return (
    <div className="space-y-4">
      <div>
        <h1 className="text-xl font-semibold text-zinc-900">Fila de aprovação</h1>
        <p className="text-sm text-zinc-500">Nenhum parecer sai sem uma pessoa aprovar ou rejeitar aqui.</p>
      </div>
      {error && <p role="alert" className="text-sm text-rose-700">{error}</p>}
      <ContractList contracts={pending} empty="Fila vazia." />
    </div>
  );
}
