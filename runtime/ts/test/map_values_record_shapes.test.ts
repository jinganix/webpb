import { describe, expect, it } from "vitest";

import { mapValues } from "../src";

// mapValues now takes an unknown record and a generic mapping so
// generated assignments like
// `this.field = Webpb.mapValues(p.field, (x) => Msg.create(x))`
// compile under strict settings (the field type is inferred from
// the mapping result, and alias records are unknown). Runtime
// behavior is unchanged: non-plain records yield {}.
describe("mapValues record shapes", () => {
  it("maps plain records and infers value types", () => {
    const source: Record<string, number> = { a: 1, b: 2 };
    const mapped = mapValues(source, (x: number) => ({ doubled: x * 2 }));
    expect(mapped).toStrictEqual({
      a: { doubled: 2 },
      b: { doubled: 4 },
    });
  });

  it("accepts unknown alias values at runtime", () => {
    const fromAlias: unknown = { a: { name: "x" } };
    const mapped = mapValues(fromAlias, (x: { name: string }) => ({
      upper: x.name.toUpperCase(),
    }));
    expect(mapped).toStrictEqual({ a: { upper: "X" } });
  });

  it("returns {} for non-plain records", () => {
    const mapping = (v: unknown) => String(v);
    expect(mapValues(undefined, mapping)).toStrictEqual({});
    expect(mapValues(null, mapping)).toStrictEqual({});
    expect(mapValues([1, 2], mapping)).toStrictEqual({});
    expect(mapValues(new Map([["a", 1]]), mapping)).toStrictEqual({});
    expect(mapValues("text", mapping)).toStrictEqual({});
  });

  it("assigns to numeric-keyed record fields like generated code", () => {
    class Holder {
      items?: Record<number, { v: number }> | null;
      constructor(p?: { items?: Record<number, { v: number }> | null }) {
        p?.items &&
          (this.items = mapValues(p.items, (x: { v: number }) => ({ v: x.v })));
      }
    }
    expect(new Holder({ items: { 1: { v: 5 } } }).items).toStrictEqual({
      1: { v: 5 },
    });
  });
});
