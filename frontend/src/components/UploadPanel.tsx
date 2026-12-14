"use client";

import { useRouter } from "next/navigation";
import { useState } from "react";
import { api } from "@/lib/api";
import { samples } from "@/lib/samples";

export function UploadPanel() {
  const router = useRouter();
  const [title, setTitle] = useState("");
  const [text, setText] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  async function send(run: () => Promise<{ id: string }>) {
    setBusy(true);
    setError("");
    try {
      const { id } = await run();
      router.push(`/contracts/${id}`);
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
      setBusy(false);
    }
  }

  return (
    <section className="rounded-xl border border-zinc-200 bg-white p-5">
      <h2 className="text-sm font-semibold text-zinc-900">Enviar documento</h2>
      <p className="mt-1 text-sm text-zinc-500">CPF, CNPJ e e-mail são mascarados antes de qualquer gravação ou chamada a modelo.</p>

      <div className="mt-4 flex flex-wrap gap-2">
        {samples.map((s) => (
          <button
            key={s.title}
            type="button"
            onClick={() => {
              setTitle(s.title);
              setText(s.text);
            }}
            className="rounded-lg border border-zinc-200 px-3 py-2 text-left text-sm transition-colors hover:border-zinc-400"
          >
            <span className="block font-medium text-zinc-900">{s.title}</span>
            <span className="block text-xs text-zinc-500">{s.hint}</span>
          </button>
        ))}
      </div>

      <form
        className="mt-4 space-y-3"
        onSubmit={(e) => {
          e.preventDefault();
          send(() => api.submit(title, text));
        }}
      >
        <label className="block">
          <span className="text-xs font-medium text-zinc-600">Título</span>
          <input
            value={title}
            onChange={(e) => setTitle(e.target.value)}
            className="mt-1 w-full rounded-lg border border-zinc-300 px-3 py-2 text-sm"
            placeholder="Contrato de prestação de serviços"
          />
        </label>
        <label className="block">
          <span className="text-xs font-medium text-zinc-600">Texto do contrato ou edital</span>
          <textarea
            value={text}
            onChange={(e) => setText(e.target.value)}
            rows={8}
            className="mt-1 w-full rounded-lg border border-zinc-300 px-3 py-2 font-mono text-xs"
            placeholder="Cole o texto ou escolha um exemplo acima"
          />
        </label>
        {error && <p role="alert" className="text-sm text-rose-700">{error}</p>}
        <div className="flex flex-wrap items-center gap-3">
          <button
            type="submit"
            disabled={busy || text.trim().length < 50}
            className="rounded-lg bg-zinc-900 px-4 py-2 text-sm font-medium text-white transition-colors hover:bg-zinc-700 disabled:opacity-40"
          >
            {busy ? "Enviando…" : "Auditar"}
          </button>
          <label className="cursor-pointer text-sm text-zinc-600 underline-offset-4 hover:underline">
            ou enviar arquivo .txt
            <input
              type="file"
              accept=".txt,text/plain"
              className="sr-only"
              onChange={(e) => {
                const file = e.target.files?.[0];
                if (file) send(() => api.upload(file));
              }}
            />
          </label>
        </div>
      </form>
    </section>
  );
}
