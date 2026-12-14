// Tipos espelhados de backend/internal/domain. Mudou lá, muda aqui.
export type Status =
  | "received"
  | "sanitized"
  | "retrieved"
  | "classified"
  | "awaiting_approval"
  | "approved"
  | "rejected"
  | "failed";

export type Risk = "low" | "medium" | "high";

export interface PolicyMatch {
  policy_id: string;
  title: string;
  score: number;
}

export interface Clause {
  index: number;
  text: string;
  policies: PolicyMatch[] | null;
  category: string;
  risk: Risk | "";
  rationale: string;
  model: string;
  routed: "specialist" | "reasoning" | "cache" | "";
  confidence: number;
  input_tokens: number;
  output_tokens: number;
  cost_usd: number;
  baseline_usd: number;
  latency_ms: number;
}

export interface Contract {
  id: string;
  title: string;
  status: Status;
  sanitized_text: string;
  pii_findings: { kind: string; count: number }[] | null;
  clauses: Clause[] | null;
  draft_opinion: string;
  final_opinion: string;
  reviewer?: string;
  review_note?: string;
  created_at: string;
  updated_at: string;
  decided_at?: string;
}

export interface ProgressEvent {
  seq: number;
  contract_id: string;
  stage: string;
  message: string;
  status: Status;
  at: string;
}

export interface AuditEntry {
  seq: number;
  actor: string;
  action: string;
  payload: string;
  prev_hash: string;
  hash: string;
  at: string;
}

export interface Metrics {
  contracts: number;
  by_status: Record<string, number>;
  clauses: number;
  by_route: Record<string, number>;
  by_risk: Record<string, number>;
  input_tokens: number;
  output_tokens: number;
  cost_usd: number;
  baseline_usd: number;
  savings_pct: number;
  avg_latency_ms: Record<string, number>;
  pending_approvals: number;
}

export const API_URL = process.env.NEXT_PUBLIC_API_URL ?? "http://localhost:8080";

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(`${API_URL}${path}`, { cache: "no-store", ...init });
  const body = await res.json().catch(() => ({}));
  if (!res.ok) throw new Error(body.error ?? `HTTP ${res.status}`);
  return body as T;
}

export const api = {
  list: () => request<Contract[]>("/api/contracts"),
  get: (id: string) => request<Contract>(`/api/contracts/${id}`),
  metrics: () => request<Metrics>("/api/metrics"),
  audit: (id: string) =>
    request<{ entries: AuditEntry[]; intact: boolean; broken_at: number }>(`/api/contracts/${id}/audit`),
  submit: (title: string, text: string) =>
    request<{ id: string }>("/api/contracts", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ title, text }),
    }),
  upload: (file: File) => {
    const form = new FormData();
    form.append("file", file);
    return request<{ id: string }>("/api/contracts", { method: "POST", body: form });
  },
  decide: (id: string, decision: "approve" | "reject", reviewer: string, note: string) =>
    request<Contract>(`/api/contracts/${id}/decision`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ decision, reviewer, note }),
    }),
  eventsURL: (id: string) => `${API_URL}/api/contracts/${id}/events`,
};
