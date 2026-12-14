import { describe, expect, it } from "vitest";
import type { ProgressEvent } from "./api";
import { isFinal, mergeEvents, usd } from "./format";

const ev = (seq: number, stage = "x"): ProgressEvent => ({
  seq, stage, contract_id: "c", message: "", status: "received", at: "",
});

describe("mergeEvents", () => {
  it("descarta repetidos e ordena por seq", () => {
    const merged = mergeEvents([ev(1), ev(3)], [ev(3), ev(2), ev(4)]);
    expect(merged.map((e) => e.seq)).toEqual([1, 2, 3, 4]);
  });
  it("versão nova do mesmo seq substitui a antiga", () => {
    expect(mergeEvents([ev(1, "a")], [ev(1, "b")])[0].stage).toBe("b");
  });
});

describe("usd", () => {
  it("mostra frações de centavo", () => {
    expect(usd(0.0004)).toBe("$0.0004");
    expect(usd(12.5)).toBe("$12.50");
  });
});

describe("isFinal", () => {
  it("só aprovado, rejeitado e falha encerram", () => {
    expect(isFinal("awaiting_approval")).toBe(false);
    expect(isFinal("approved")).toBe(true);
  });
});
