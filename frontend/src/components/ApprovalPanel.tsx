"use client";

import { useState } from "react";
import { api, type Contract } from "@/lib/api";

// Fecha o HITL: sem esta decisão não existe parecer final.
export function ApprovalPanel({ contract, onDone }: { contract: Contract; onDone: () => void }) {
  const [reviewer, setReviewer] = useState("");
  const [note, setNote] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  if (contract.status === "approved" || contract.status === "rejected") {
    return (
      <section className="rounded-xl border border-zinc-200 bg-white p-4">
        <h2 className="text-sm font-semibold text-zinc-900">Parecer final</h2>
        <p className="mt-2 whitespace-pre-line text-sm text-zinc-800">{contract.final_opinion}</p>
      </section>
    );
  }
  if (contract.status !== "awaiting_approval") {
    return (
      <section className="rounded-xl border border-dashed border-zinc-300 p-4 text-sm text-zinc-500">
        O parecer preliminar aparece aqui quando a esteira terminar.
      </section>
    );
  }

  async function decide(decision: "approve" | "reject") {
    setBusy(true);
    setError("");
    try {
      await api.decide(contract.id, decision, reviewer, note);
      onDone();
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    } finally {
      setBusy(false);
    }
  }

  return (
    <section className="rounded-xl border border-indigo-200 bg-indigo-50/50 p-4">
      <h2 className="text-sm font-semibold text-zinc-900">Parecer preliminar · aprovação humana</h2>
      <p className="mt-2 text-sm text-zinc-800">{contract.draft_opinion}</p>
      <div className="mt-4 grid gap-3 sm:grid-cols-2">
        <label className="block">
          <span className="text-xs font-medium text-zinc-600">Quem revisa</span>
          <input value={reviewer} onChange={(e) => setReviewer(e.target.value)} className="mt-1 w-full rounded-lg border border-zinc-300 bg-white px-3 py-2 text-sm" placeholder="ana.juridico" />
        </label>
        <label className="block">
          <span className="text-xs font-medium text-zinc-600">Observação (obrigatória para rejeitar)</span>
          <input value={note} onChange={(e) => setNote(e.target.value)} className="mt-1 w-full rounded-lg border border-zinc-300 bg-white px-3 py-2 text-sm" />
        </label>
      </div>
      {error && <p role="alert" className="mt-3 text-sm text-rose-700">{error}</p>}
      <div className="mt-4 flex gap-2">
        <button type="button" disabled={busy || !reviewer.trim()} onClick={() => decide("approve")} className="rounded-lg bg-emerald-700 px-4 py-2 text-sm font-medium text-white transition-colors hover:bg-emerald-800 disabled:opacity-40">
          Aprovar parecer
        </button>
        <button type="button" disabled={busy || !reviewer.trim() || !note.trim()} onClick={() => decide("reject")} className="rounded-lg border border-rose-300 bg-white px-4 py-2 text-sm font-medium text-rose-800 transition-colors hover:bg-rose-50 disabled:opacity-40">
          Rejeitar
        </button>
      </div>
    </section>
  );
}
