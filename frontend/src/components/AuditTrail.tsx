"use client";

import { useEffect, useState } from "react";
import { api, type AuditEntry } from "@/lib/api";

// Mostra a trilha e o resultado da verificação dos hashes feita no servidor.
export function AuditTrail({ id, version }: { id: string; version: string }) {
  const [data, setData] = useState<{ entries: AuditEntry[]; intact: boolean } | null>(null);
  useEffect(() => {
    api.audit(id).then(setData).catch(() => setData(null));
  }, [id, version]);
  if (!data) return null;
  return (
    <section className="rounded-xl border border-zinc-200 bg-white p-4">
      <div className="flex items-center justify-between">
        <h2 className="text-sm font-semibold text-zinc-900">Trilha de auditoria</h2>
        <span className={`text-xs font-medium ${data.intact ? "text-emerald-700" : "text-rose-700"}`}>
          {data.intact ? "✓ cadeia de hashes íntegra" : "✗ cadeia adulterada"}
        </span>
      </div>
      <ol className="mt-3 space-y-2 text-xs">
        {data.entries.map((e) => (
          <li key={e.seq} className="grid grid-cols-[auto_1fr_auto] gap-3">
            <span className="tabular-nums text-zinc-400">#{e.seq}</span>
            <span className="text-zinc-800">
              {e.action} <span className="text-zinc-500">por {e.actor}</span>
            </span>
            <code className="text-zinc-400" title={e.hash}>{e.hash.slice(0, 10)}…</code>
          </li>
        ))}
      </ol>
    </section>
  );
}
