export const GENERATE_HELP = `Usage: webpb generate [options] -- <files.proto...>

Generate TypeScript from protobuf definitions using the webpb protoc plugin.

Options:
  -o, --out <dir>              Output directory (--ts_out), required
  -I, --include <dir>          Additional proto include path (repeatable)
      --no-webpb-proto         Skip bundled webpb/WebpbExtend.proto includes
      --protoc <path>          Path to protoc (default: PATH, then auto-download)
      --plugin <path>          Path to webpb-protoc-ts (default: auto-download)
      --webpb-version <ver>    webpb release version for plugin download
      --protobuf-version <ver> protoc version for auto-download (default: bundled)
  -h, --help                   Show this help

Environment variables:
  PROTOC                       Path to protoc
  WEBPB_PROTOC_TS              Path to webpb-protoc-ts
  WEBPB_VERSION                webpb release version for plugin download
  WEBPB_PROTOBUF_VERSION       protoc version for auto-download

Examples:
  webpb generate -o src/generated -I protos protos/*.proto
  webpb generate --out generated/proto --include ../proto src/*.proto
`;

export interface GenerateArgs {
  help?: boolean;
  out?: string;
  includes: string[];
  webpbProto: boolean;
  protoc?: string;
  plugin?: string;
  webpbVersion?: string;
  protobufVersion?: string;
  protoFiles: string[];
}

export function parseGenerateArgs(argv: string[]): GenerateArgs {
  const result: GenerateArgs = {
    includes: [],
    protoFiles: [],
    webpbProto: true,
  };

  let index = 0;
  const nextValue = (flag: string): string => {
    const value = argv[index + 1];
    // A following flag (or the `--` separator) is a missing value, not a
    // value: `-o --include x` used to silently set out="--include" and
    // treat x as a proto file. Dash-leading values remain available via
    // the --flag=value and compact -o<dir> forms.
    if (value === undefined || (value.startsWith("-") && value.length > 1)) {
      throw new Error(`Missing value for ${flag}`);
    }
    index += 1;
    return value;
  };
  while (index < argv.length) {
    const arg = argv[index];
    if (arg === "--") {
      result.protoFiles.push(...argv.slice(index + 1));
      break;
    }
    // Support --flag=value and compact -I<path> / -o<dir> forms.
    if (arg.startsWith("--") && arg.includes("=")) {
      const separator = arg.indexOf("=");
      const name = arg.slice(0, separator);
      const inlineValue = arg.slice(separator + 1);
      // An empty inline value (`--include=`) used to reach protoc as an
      // empty -I path and fail there with a cryptic error; treat it like
      // the missing-value case of the space-separated form.
      if (inlineValue === "") {
        throw new Error(`Missing value for ${name}`);
      }
      switch (name) {
        case "--out":
          result.out = inlineValue;
          break;
        case "--include":
          result.includes.push(inlineValue);
          break;
        case "--protoc":
          result.protoc = inlineValue;
          break;
        case "--plugin":
          result.plugin = inlineValue;
          break;
        case "--webpb-version":
          result.webpbVersion = inlineValue;
          break;
        case "--protobuf-version":
          result.protobufVersion = inlineValue;
          break;
        default:
          throw new Error(`Unknown option: ${arg}`);
      }
      index += 1;
      continue;
    }
    if (arg.length > 2 && (arg.startsWith("-I") || arg.startsWith("-o"))) {
      const value = arg.slice(2).replace(/^=/, "");
      if (value === "") {
        throw new Error(`Missing value for ${arg.slice(0, 2)}`);
      }
      if (arg[1] === "I") {
        result.includes.push(value);
      } else {
        result.out = value;
      }
      index += 1;
      continue;
    }
    switch (arg) {
      case "-o":
      case "--out":
        result.out = nextValue(arg);
        break;
      case "-I":
      case "--include":
        result.includes.push(nextValue(arg));
        break;
      case "--no-webpb-proto":
        result.webpbProto = false;
        break;
      case "--protoc":
        result.protoc = nextValue(arg);
        break;
      case "--plugin":
        result.plugin = nextValue(arg);
        break;
      case "--webpb-version":
        result.webpbVersion = nextValue(arg);
        break;
      case "--protobuf-version":
        result.protobufVersion = nextValue(arg);
        break;
      case "-h":
      case "--help":
        return { help: true, includes: [], protoFiles: [], webpbProto: true };
      default:
        if (arg.startsWith("-")) {
          throw new Error(`Unknown option: ${arg}`);
        }
        result.protoFiles.push(arg);
        break;
    }
    index += 1;
  }

  return result;
}
