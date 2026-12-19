import { describe, expect, it } from "vitest";
import { bytesFromAlias, bytesToAlias } from "../src";

// Bytes fields cross the wire (Jackson, Go encoding/json) as base64
// strings but live in TS classes as Uint8Array. The helpers convert
// between the forms, mirroring the Go runtime's toBytes acceptance:
// padded and unpadded standard base64, URL-safe alphabet accepted.
describe("bytesFromAlias / bytesToAlias", () => {
  it("round-trips every byte value through canonical base64", () => {
    const bytes = Uint8Array.from({ length: 256 }, (_, i) => i);
    const encoded = bytesToAlias(bytes);
    expect(encoded).toBe(Buffer.from(bytes).toString("base64"));
    expect(bytesFromAlias(encoded)).toEqual(bytes);
  });

  it.each([
    ["", new Uint8Array([])],
    ["YQ==", new Uint8Array([97])],
    ["YWI=", new Uint8Array([97, 98])],
    ["YWJj", new Uint8Array([97, 98, 99])],
    ["aGVsbG8=", new Uint8Array([104, 101, 108, 108, 111])],
  ])("decodes %j", (wire, expected) => {
    expect(bytesFromAlias(wire)).toEqual(expected);
  });

  it.each([
    ["aGVsbG8", new Uint8Array([104, 101, 108, 108, 111])],
    ["YWI", new Uint8Array([97, 98])],
    ["-/8=", new Uint8Array([251, 255])],
  ])("decodes unpadded/url-safe %j", (wire, expected) => {
    expect(bytesFromAlias(wire)).toEqual(expected);
  });

  it.each(["YQ=", "Y", "aGVs bG8=", "aGVsbG8*==", "====", "YQ==="])(
    "rejects malformed base64 %j",
    (wire) => {
      expect(() => bytesFromAlias(wire)).toThrow(/base64/);
    },
  );

  it("passes through in-memory forms on decode", () => {
    const bytes = new Uint8Array([1, 2, 3]);
    expect(bytesFromAlias(bytes)).toBe(bytes);
    expect(bytesFromAlias([1, 2, 3])).toEqual(bytes);
    expect(bytesFromAlias(new Uint8Array([1, 2, 3]).buffer)).toEqual(bytes);
  });

  it.each([300, -1, 1.5, "a", null])(
    "rejects invalid numeric array %j like the Go runtime",
    (element) => {
      const values = [element];
      expect(() => bytesFromAlias(values)).toThrow(/byte values/);
      expect(() => bytesToAlias(values)).toThrow(/byte values/);
    },
  );

  it("rejects non-string scalars on decode", () => {
    expect(() => bytesFromAlias(42)).toThrow(/base64/);
    expect(() => bytesFromAlias(null)).toThrow(/base64/);
    expect(() => bytesFromAlias({ 0: 104 })).toThrow(/base64/);
  });

  it("already-encoded strings pass through on encode", () => {
    expect(bytesToAlias("aGVsbG8=")).toBe("aGVsbG8=");
    expect(bytesToAlias(new Uint8Array([]))).toBe("");
    expect(bytesToAlias([104, 105])).toBe("aGk=");
  });
});
