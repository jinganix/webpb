import { describe, expect, it } from "vitest";
import { parseGenerateArgs } from "../src/cli/parse-args.js";
import { query } from "../src/index.js";

describe("parseGenerateArgs compact equals form", () => {
  it("strips = in -o=dir and -I=dir", () => {
    const parsed = parseGenerateArgs(["-o=out", "-I=protos", "a.proto"]);
    expect(parsed.out).toBe("out");
    expect(parsed.includes).toEqual(["protos"]);
  });
});

describe("query empty-key parity", () => {
  it("skips empty flag values like Go and Java", () => {
    expect(query("?", { "": "" })).toBe("");
    expect(query("?", { "": "debug" })).toBe("?debug");
  });
});
