"use client";

import { useState } from "react";
import type { Contract } from "@/lib/api";
import { routeLabel, usd } from "@/lib/format";
import { RiskBadge } from "./RiskBadge";

const edge = { high: "border-l-rose-500", medium: "border-l-amber-400", low: "border-l-emerald-500", "": "border-l-zinc-200" };

// Tela dividida: o documento sanitizado à esquerda, a análise da cláusula escolhida à direita.
export function ClauseViewer({ contract }: { contract: Contract }) {
  const clauses = contract.clauses ?? [];
  const [selected, setSelected] = useState(0);
  const clause = clauses[selected];

  if (clauses.length === 0) {
    return <div className="h-64 animate-pulse rounded-xl bg-zinc-100" aria-label="Segmentando o documento" />;
  }

  return (
    <div className="grid gap-4 lg:grid-cols-2">
      <section className="max-h-[70vh] overflow-y-auto rounded-xl border border-zinc-200 bg-white p-4">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <h2 className="text-sm font-semibold text-zinc-900">Documento (sanitizado)</h2>
          {contract.pii_findings?.length ? (
            <p className="text-xs text-zinc-500">
              Mascarado: {contract.pii_findings.map((p) => `${p.count} ${p.kind}`).join(", ")}
            </p>
          ) : null}
        </div>
        <ol className="mt-3 space-y-2">
          {clauses.map((c, i) => (
            <li key={c.index}>
              <button
                type="button"
                onClick={() => setSelected(i)}
                aria-current={i === selected}
                className={`w-full rounded-r-lg border-l-4 px-3 py-2 text-left text-sm leading-relaxed transition-colors ${edge[c.risk]} ${
                  i === selected ? "bg-zinc-100" : "hover:bg-zinc-50"
                }`}
              >
                {c.text}
              </button>
            </li>
          ))}
        </ol>
      </section>

      <section className="rounded-xl border border-zinc-200 bg-white p-4 lg:sticky lg:top-4 lg:self-start">
        <div className="flex items-center justify-between gap-2">
          <h2 className="text-sm font-semibold text-zinc-900">Cláusula {selected + 1}</h2>
          <RiskBadge risk={clause.risk} />
        </div>
        {clause.routed ? (
          <dl className="mt-4 space-y-3 text-sm">
            <div>
              <dt className="text-xs font-medium text-zinc-500">Categoria</dt>
              <dd className="text-zinc-900">{clause.category}</dd>
            </div>
            <div>
              <dt className="text-xs font-medium text-zinc-500">Justificativa</dt>
              <dd className="text-zinc-800">{clause.rationale}</dd>
            </div>
            <div>
              <dt className="text-xs font-medium text-zinc-500">Roteamento</dt>
              <dd className="text-zinc-800">
                {routeLabel[clause.routed]} · <code className="text-xs">{clause.model}</code> · confiança {(clause.confidence * 100).toFixed(0)}%
              </dd>
            </div>
            <div>
              <dt className="text-xs font-medium text-zinc-500">Custo</dt>
              <dd className="tabular-nums text-zinc-800">
                {usd(clause.cost_usd)} <span className="text-zinc-400">(no raciocínio: {usd(clause.baseline_usd)})</span> · {clause.input_tokens + clause.output_tokens} tokens · {clause.latency_ms} ms
              </dd>
            </div>
          </dl>
        ) : (
          <p className="mt-4 text-sm text-zinc-500">Ainda não classificada.</p>
        )}
        {clause.policies && clause.policies.length > 0 && (
          <div className="mt-4">
            <p className="text-xs font-medium text-zinc-500">Políticas recuperadas (RRF)</p>
            <ul className="mt-2 space-y-1">
              {clause.policies.map((p) => (
                <li key={p.policy_id} className="flex justify-between gap-2 text-sm">
                  <span>
                    <code className="text-xs text-zinc-500">{p.policy_id}</code> {p.title}
                  </span>
                  <span className="tabular-nums text-xs text-zinc-400">{p.score.toFixed(4)}</span>
                </li>
              ))}
            </ul>
          </div>
        )}
      </section>
    </div>
  );
}
