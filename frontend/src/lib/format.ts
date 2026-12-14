import type { ProgressEvent, Risk, Status } from "./api";

// Junta eventos do histórico e do ao vivo sem repetir e na ordem do servidor.
// O EventSource reconecta sozinho e o backend reenvia a partir do Last-Event-ID,
// mas um evento pode chegar duas vezes na virada.
export function mergeEvents(current: ProgressEvent[], incoming: ProgressEvent[]): ProgressEvent[] {
  const bySeq = new Map(current.map((e) => [e.seq, e]));
  for (const e of incoming) bySeq.set(e.seq, e);
  return [...bySeq.values()].sort((a, b) => a.seq - b.seq);
}

export function usd(value: number): string {
  // centavos de dólar somem em cláusula barata: quatro casas abaixo de 1 centavo
  const digits = value > 0 && value < 0.01 ? 4 : 2;
  return new Intl.NumberFormat("en-US", { style: "currency", currency: "USD", minimumFractionDigits: digits, maximumFractionDigits: digits }).format(value);
}

export const riskLabel: Record<Risk, string> = { low: "Baixo", medium: "Médio", high: "Alto" };

export const riskClass: Record<Risk, string> = {
  low: "bg-emerald-50 text-emerald-800 ring-emerald-600/20",
  medium: "bg-amber-50 text-amber-800 ring-amber-600/20",
  high: "bg-rose-50 text-rose-800 ring-rose-600/20",
};

export const statusLabel: Record<Status, string> = {
  received: "Recebido",
  sanitized: "Segmentado",
  retrieved: "Políticas recuperadas",
  classified: "Classificado",
  awaiting_approval: "Aguardando aprovação",
  approved: "Aprovado",
  rejected: "Rejeitado",
  failed: "Falhou",
};

export const routeLabel: Record<string, string> = {
  specialist: "Especialista (fine-tuned)",
  reasoning: "Raciocínio",
  cache: "Cache semântico",
};

export function isFinal(s: Status): boolean {
  return s === "approved" || s === "rejected" || s === "failed";
}
