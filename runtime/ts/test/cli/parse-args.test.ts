import { describe, expect, it } from "vitest";
import { parseGenerateArgs } from "../../src/cli/parse-args";

describe("parseGenerateArgs", () => {
  it("should return help when --help is passed", () => {
    const parsed = parseGenerateArgs(["--help"]);
    expect(parsed.help).toBe(true);
  });

  it("should parse output, includes, and proto files", () => {
    const parsed = parseGenerateArgs([
      "-o",
      "out",
      "-I",
      "inc",
      "--include",
      "inc2",
      "--no-webpb-proto",
      "--protoc",
      "/bin/protoc",
      "--plugin",
      "/bin/plugin",
      "--webpb-version",
      "1.0.0",
      "--protobuf-version",
      "4.0.0",
      "a.proto",
      "b.proto",
    ]);

    expect(parsed).toStrictEqual({
      includes: ["inc", "inc2"],
      out: "out",
      plugin: "/bin/plugin",
      protoFiles: ["a.proto", "b.proto"],
      protobufVersion: "4.0.0",
      protoc: "/bin/protoc",
      webpbProto: false,
      webpbVersion: "1.0.0",
    });
  });

  it("should collect proto files after -- separator", () => {
    const parsed = parseGenerateArgs(["-o", "out", "--", "a.proto", "b.proto"]);
    expect(parsed.protoFiles).toStrictEqual(["a.proto", "b.proto"]);
  });

  it("should throw when an option value is missing", () => {
    expect(() => parseGenerateArgs(["--out"])).toThrow(
      "Missing value for --out",
    );
    expect(() => parseGenerateArgs(["-o", "out", "-I"])).toThrow(
      "Missing value for -I",
    );
  });

  it("should parse --flag=value and compact -I forms", () => {
    const parsed = parseGenerateArgs([
      "--out=out",
      "-Iinc",
      "--protoc=/bin/protoc",
      "a.proto",
    ]);
    expect(parsed.out).toBe("out");
    expect(parsed.includes).toStrictEqual(["inc"]);
    expect(parsed.protoc).toBe("/bin/protoc");
    expect(parsed.protoFiles).toStrictEqual(["a.proto"]);
  });

  it("should throw when an option value is another flag", () => {
    expect(() => parseGenerateArgs(["-o", "--include", "x", "a.proto"])).toThrow(
      "Missing value for -o",
    );
    expect(() => parseGenerateArgs(["--protoc", "--plugin", "p"])).toThrow(
      "Missing value for --protoc",
    );
    expect(() => parseGenerateArgs(["-o", "--", "a.proto"])).toThrow(
      "Missing value for -o",
    );
  });

  it("should throw when an inline option value is empty", () => {
    // `--include=` used to reach protoc as an empty -I path.
    expect(() => parseGenerateArgs(["--out", "out", "--include="])).toThrow(
      "Missing value for --include",
    );
    expect(() => parseGenerateArgs(["--out="])).toThrow(
      "Missing value for --out",
    );
    expect(() => parseGenerateArgs(["-o="])).toThrow("Missing value for -o");
  });

  it("should throw when option is unknown", () => {
    expect(() => parseGenerateArgs(["--unknown"])).toThrow(
      "Unknown option: --unknown",
    );
  });
});
