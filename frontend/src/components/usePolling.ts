"use client";

import { useEffect, useState } from "react";

// Busca de novo a cada intervalo. O painel não precisa de SSE: o tempo real
// fica na tela do contrato, onde a timeline mostra cada etapa.
export function usePolling<T>(load: () => Promise<T>, ms = 3000): { data: T | null; error: string } {
  const [data, setData] = useState<T | null>(null);
  const [error, setError] = useState("");
  useEffect(() => {
    let alive = true;
    const tick = () =>
      load()
        .then((d) => alive && (setData(d), setError("")))
        .catch((e) => alive && setError(e instanceof Error ? e.message : String(e)));
    tick();
    const id = setInterval(tick, ms);
    return () => {
      alive = false;
      clearInterval(id);
    };
    // load é estável (função de módulo); reexecutar a cada render criaria intervalos em série
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [ms]);
  return { data, error };
}
