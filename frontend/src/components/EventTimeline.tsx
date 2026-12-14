"use client";

import { useEffect, useState } from "react";
import { api, type ProgressEvent } from "@/lib/api";
import { mergeEvents } from "@/lib/format";

const stageLabel: Record<string, string> = {
  upload: "Ingestão e PII",
  ingest: "Segmentação",
  rag: "Hybrid RAG",
  router: "Model Router",
  hitl: "Auditoria",
  decision: "Decisão humana",
};

// Abre o SSE do contrato. Cada evento novo também avisa o pai (onEvent) para
// ele recarregar o contrato: a timeline é o gatilho, o estado vem da API.
export function EventTimeline({ id, onEvent }: { id: string; onEvent: () => void }) {
  const [events, setEvents] = useState<ProgressEvent[]>([]);
  const [connected, setConnected] = useState(false);

  useEffect(() => {
    const source = new EventSource(api.eventsURL(id));
    source.onopen = () => setConnected(true);
    source.onerror = () => setConnected(false); // o EventSource reconecta sozinho
    source.addEventListener("progress", (msg) => {
      const e = JSON.parse((msg as MessageEvent).data) as ProgressEvent;
      setEvents((cur) => mergeEvents(cur, [e]));
      onEvent();
    });
    return () => source.close();
  }, [id, onEvent]);

  return (
    <section className="rounded-xl border border-zinc-200 bg-white p-4">
      <div className="flex items-center justify-between">
        <h2 className="text-sm font-semibold text-zinc-900">Timeline</h2>
        <span className="flex items-center gap-1.5 text-xs text-zinc-500">
          <span className={`size-2 rounded-full ${connected ? "bg-emerald-500" : "bg-zinc-300"}`} aria-hidden />
          {connected ? "ao vivo (SSE)" : "reconectando"}
        </span>
      </div>
      <ol className="mt-4 space-y-4 border-l border-zinc-200 pl-4">
        {events.map((e) => (
          <li key={e.seq} className="relative">
            <span className="absolute -left-[21px] top-1 size-2.5 rounded-full border-2 border-white bg-zinc-800" aria-hidden />
            <p className="text-xs font-medium text-zinc-500">
              {stageLabel[e.stage] ?? e.stage} · {new Date(e.at).toLocaleTimeString("pt-BR")}
            </p>
            <p className="text-sm text-zinc-800">{e.message}</p>
          </li>
        ))}
        {events.length === 0 && <li className="text-sm text-zinc-400">Esperando o primeiro evento…</li>}
      </ol>
    </section>
  );
}
