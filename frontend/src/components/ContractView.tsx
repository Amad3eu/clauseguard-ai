"use client";

import Link from "next/link";
import { useCallback, useEffect, useState } from "react";
import { api, type Contract } from "@/lib/api";
import { ApprovalPanel } from "./ApprovalPanel";
import { AuditTrail } from "./AuditTrail";
import { ClauseViewer } from "./ClauseViewer";
import { EventTimeline } from "./EventTimeline";
import { StatusBadge } from "./StatusBadge";

export function ContractView({ id }: { id: string }) {
  const [contract, setContract] = useState<Contract | null>(null);
  const [error, setError] = useState("");

  // useCallback: a timeline reabre o SSE se esta função mudar de identidade
  const reload = useCallback(() => {
    api.get(id).then(setContract).catch((e: Error) => setError(e.message));
  }, [id]);

  useEffect(reload, [reload]);

  if (error) return <p role="alert" className="text-sm text-rose-700">{error}</p>;

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <Link href="/" className="text-xs text-zinc-500 hover:underline">← Painel</Link>
          <h1 className="text-xl font-semibold text-zinc-900">{contract?.title ?? "Carregando…"}</h1>
        </div>
        {contract && <StatusBadge status={contract.status} />}
      </div>
      <div className="grid gap-4 xl:grid-cols-[1fr_320px]">
        <div className="space-y-4">
          {contract && <ApprovalPanel contract={contract} onDone={reload} />}
          {contract && <ClauseViewer contract={contract} />}
        </div>
        <div className="space-y-4">
          <EventTimeline id={id} onEvent={reload} />
          {contract && <AuditTrail id={id} version={contract.updated_at} />}
        </div>
      </div>
    </div>
  );
}
