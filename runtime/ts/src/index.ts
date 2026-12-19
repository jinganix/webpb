export type Constructor<T> = {
  new (): T;
  fromAlias(data?: unknown): T;
};

export interface WebpbMessage {
  webpbMeta(): WebpbMeta;

  toWebpbAlias(): unknown;
}

export interface WebpbMeta {
  class: string;

  method: string;

  context: string;

  path: string;
}

// Framework-neutral field validation rule emitted as
// `<Message>Validation` descriptor objects when the
// `(f_opts).ts.validation_object` option is enabled.
// Only constraints declared in `(opts).opt.valid` are present.
// Usage sites bridge it to zod / class-validator / form libs, e.g.
// `{ code: { minLen: 1, maxLen: 64 } }`.
export interface WebpbValidationRule {
  required?: boolean;

  notBlank?: boolean;

  minLen?: number;

  maxLen?: number;

  min?: number | string;

  max?: number | string;

  pattern?: string;

  patternFlags?: string;

  email?: boolean;

  // Cascaded validation for nested message fields.
  valid?: boolean;
}

export type WebpbValidation = Record<string, WebpbValidationRule>;

function isPlainObject(value: unknown): value is Record<string, unknown> {
  if (value === null || typeof value !== "object" || Array.isArray(value)) {
    return false;
  }
  const prototype = Object.getPrototypeOf(value);
  return prototype === null || prototype === Object.prototype;
}

function isObject(value: unknown): value is Record<string, unknown> {
  return value !== null && typeof value === "object" && !Array.isArray(value);
}

function getAliasConverter(value: unknown): (() => unknown) | undefined {
  if (!isObject(value)) {
    return undefined;
  }
  const record = value as Record<string, unknown>;
  if (typeof record.toAlias === "function") {
    return record.toAlias.bind(value);
  }
  if (typeof record.toWebpbAlias === "function") {
    return record.toWebpbAlias.bind(value);
  }
  return undefined;
}

function hasAliasMethod(value: unknown): boolean {
  return getAliasConverter(value) !== undefined;
}

function toAliasedValue(value: unknown): unknown {
  const convert = getAliasConverter(value);
  return convert ? convert() : value;
}

// Recursively converts nested message values inside plain objects, Maps and
// arrays, matching Go toAliasValue which recurses into slices/maps.
// Scalars and non-message class instances are returned unchanged.
function toAliasDeep(value: unknown): unknown {
  if (hasAliasMethod(value)) {
    return toAliasedValue(value);
  }
  if (Array.isArray(value)) {
    return value.map(toAliasDeep);
  }
  if (value instanceof Map) {
    const out = new Map<unknown, unknown>();
    for (const [mapKey, mapValue] of value.entries()) {
      if (typeof mapKey === "string" && isUnsafeKey(mapKey)) {
        continue;
      }
      out.set(mapKey, toAliasDeep(mapValue));
    }
    return out;
  }
  if (isPlainObject(value)) {
    const out: Record<string, unknown> = {};
    for (const [plainKey, plainValue] of Object.entries(value)) {
      if (isUnsafeKey(plainKey)) {
        continue;
      }
      out[plainKey] = toAliasDeep(plainValue);
    }
    return out;
  }
  return value;
}

function isUnsafeKey(key: string): boolean {
  return key === "__proto__" || key === "constructor" || key === "prototype";
}

function unwrapMessage(src: object): Record<string, unknown> {
  const plain: Record<string, unknown> = {};
  for (const [key, value] of Object.entries(src)) {
    if (key === "webpbMeta" || isUnsafeKey(key)) {
      continue;
    }
    if (typeof value !== "function") {
      plain[key] = value;
    }
  }
  return plain;
}

function normalizeAssignSource(src: unknown): Record<string, unknown> | null {
  if (src === null || src === undefined) {
    return null;
  }
  if (isPlainObject(src)) {
    return src;
  }
  if (typeof src !== "object" || Array.isArray(src)) {
    return null;
  }
  const record = src as Record<string, unknown>;
  if (typeof record.toWebpbAlias === "function") {
    const aliased = record.toWebpbAlias.call(src);
    if (isPlainObject(aliased)) {
      return aliased;
    }
  }
  return unwrapMessage(src);
}

export function assign(
  src: unknown,
  dest: unknown,
  excludes: readonly string[] = [],
): void {
  const normalized = normalizeAssignSource(src);
  if (!normalized || !isObject(dest)) {
    return;
  }
  const skip = new Set(excludes);
  for (const [key, value] of Object.entries(normalized)) {
    if (isUnsafeKey(key)) {
      continue;
    }
    if (value !== undefined && !skip.has(key)) {
      dest[key] = value;
    }
  }
}

export function getter(data: unknown, path: string): unknown {
  if (data === null || data === undefined) {
    return null;
  }
  const keys = path.split(".").filter((key) => key.length > 0);
  if (keys.length === 0) {
    return data;
  }
  let current: unknown = data;
  for (const key of keys) {
    if (isUnsafeKey(key)) {
      return null;
    }
    // Arrays index by numeric segment and Maps by string key, matching
    // the Go Getter slice/map traversal; other non-objects stop here.
    if (Array.isArray(current)) {
      if (!/^\d+$/.test(key)) {
        return null;
      }
      const index = Number(key);
      if (index >= current.length) {
        return null;
      }
      current = current[index];
    } else if (current instanceof Map) {
      if (!current.has(key)) {
        return null;
      }
      current = current.get(key);
    } else {
      if (!isObject(current)) {
        return null;
      }
      if (!Object.prototype.hasOwnProperty.call(current, key)) {
        return null;
      }
      current = current[key];
    }
    if (current === null || current === undefined) {
      return null;
    }
  }
  return current;
}

// encodeURIComponent throws URIError on unpaired surrogates, which are
// reachable through JSON "\ud800" escapes. The URL standard replaces
// unpaired surrogates with U+FFFD before percent-encoding (the same
// result TextEncoder produces), so encoding must sanitize first
// instead of crashing the request build.
function encodeComponent(value: string): string {
  return encodeURIComponent(
    value.replace(
      /[\uD800-\uDBFF](?![\uDC00-\uDFFF])|(?<![\uD800-\uDBFF])[\uDC00-\uDFFF]/g,
      "\uFFFD",
    ),
  );
}

// Percent-encodes one path placeholder value (generated webpbMeta paths).
// Null/undefined render as an empty segment instead of "null"/"undefined".
export function encodePathSegment(value: unknown): string {
  if (value === null || value === undefined) {
    return "";
  }
  return encodeComponent(String(value));
}

export function query(pre: string, params: { [key: string]: unknown }): string {
  const queries: string[] = [];
  const pushQuery = (key: string, value: string): void => {
    if (key && value) {
      queries.push(`${key}=${encodeComponent(value)}`);
    }
  };
  for (const key of Object.keys(params).sort()) {
    const value = params[key];
    if (value === null || value === undefined || typeof value === "function") {
      continue;
    }
    // Flag-only query segments ("?debug") carry an empty key; emit the
    // bare value, matching the Go and Java path formatters. Arrays emit
    // one bare segment per element, like the Java repeated-parameter
    // form below.
    if (key === "") {
      if (Array.isArray(value)) {
        for (const element of value) {
          if (
            element !== null &&
            element !== undefined &&
            String(element) !== ""
          ) {
            queries.push(encodeComponent(String(element)));
          }
        }
      } else if (!isPlainObject(value) && String(value) !== "") {
        queries.push(encodeComponent(String(value)));
      }
      continue;
    }
    // Arrays (repeated fields) emit one key=value per element, matching
    // the Java runtime (formatPath repeated params and updateMessage
    // collection handling) and Go Query. Comma-joining into a single
    // parameter made the Java server store "a,b" as one element.
    if (Array.isArray(value)) {
      for (const element of value) {
        if (element !== null && element !== undefined) {
          pushQuery(key, String(element));
        }
      }
      continue;
    }
    if (isPlainObject(value)) {
      for (const mapKey of Object.keys(value).sort()) {
        const mapValue = value[mapKey];
        if (mapValue === undefined || mapValue === null || mapValue === "") {
          mapKey && pushQuery(key, mapKey);
        } else {
          mapKey && pushQuery(key, `${mapKey},${mapValue}`);
        }
      }
      continue;
    }
    pushQuery(key, String(value));
  }
  return queries.length ? `${pre}${queries.join("&")}` : "";
}

export function toAlias(
  data: unknown,
  aliases: { [key: string]: string },
): unknown {
  // Empty-value semantics (S3 parity note): TS keeps null (e.g.
  // toAlias({a:null}, {a:"a_"}) yields {a_:null}) and only skips undefined
  // and functions. Go ToAlias drops nil pointer/interface/map/slice fields
  // (see Go isUnset). So TS null vs Go nil is a documented gap: TS preserves
  // explicit null, Go omits nil.
  // Nested messages inside plain-object/Map/array values are converted
  // recursively via toAliasDeep, matching Go toAliasValue recursion (S2).
  if (!isObject(data)) {
    return data;
  }
  const src = isPlainObject(data) ? data : unwrapMessage(data);
  const obj: Record<string, unknown> = {};
  for (const [key, value] of Object.entries(src)) {
    if (key === "webpbMeta" || isUnsafeKey(key)) {
      continue;
    }
    if (typeof value === "function") {
      continue;
    }
    let outKey = key;
    if (Object.prototype.hasOwnProperty.call(aliases, key) && aliases[key]) {
      const alias = aliases[key];
      if (isUnsafeKey(alias)) {
        continue;
      }
      outKey = alias;
    }
    obj[outKey] = toAliasDeep(value);
  }
  return obj;
}

// Generic so generated assignments compile under strict settings:
// `this.field = Webpb.mapValues(p.field, (x) => Msg.create(x))` must
// infer the mapped value type, accept the unknown values read from
// an alias record in fromAlias, and let the callback treat each
// entry as the message it converts (any, matching the untyped
// record walk). Non-plain records still yield {} at runtime.
const BASE64_ALPHABET =
  "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/";

function base64Value(code: number): number {
  if (code >= 65 && code <= 90) return code - 65;
  if (code >= 97 && code <= 122) return code - 71;
  if (code >= 48 && code <= 57) return code + 4;
  if (code === 43 || code === 45) return 62;
  if (code === 47 || code === 95) return 63;
  return -1;
}

// Uint8Array.from silently wraps out-of-range floats and coerces
// non-numbers to 0; Go's toBytes rejects all of those.
function toBytes(values: unknown[]): Uint8Array {
  return Uint8Array.from(values, (element) => {
    if (
      typeof element !== "number" ||
      !Number.isInteger(element) ||
      element < 0 ||
      element > 255
    ) {
      throw new Error(
        `expected byte values for bytes field, got ${JSON.stringify(element)}`,
      );
    }
    return element;
  });
}

// Decodes the base64 wire form of a bytes field (the form Jackson and
// Go's encoding/json produce) into a Uint8Array, mirroring the Go
// runtime's toBytes acceptance: standard alphabet, padded or
// unpadded (URL-safe '-_' also accepted, as Jackson accepts it).
// Uint8Array/ArrayBuffer/number[] inputs pass through converted, so
// in-memory alias forms round-trip as well.
export function bytesFromAlias(value: unknown): Uint8Array {
  if (value instanceof Uint8Array) {
    return value;
  }
  if (value instanceof ArrayBuffer) {
    return new Uint8Array(value);
  }
  if (Array.isArray(value)) {
    return toBytes(value);
  }
  if (typeof value !== "string") {
    throw new Error(
      `expected base64 string for bytes field, got ${typeof value}`,
    );
  }
  const normalized = value.replace(/-/g, "+").replace(/_/g, "/");
  const padding = normalized.endsWith("==")
    ? 2
    : normalized.endsWith("=")
      ? 1
      : 0;
  const core = padding ? normalized.slice(0, -padding) : normalized;
  if (
    (padding > 0 && normalized.length % 4 !== 0) ||
    core.length % 4 === 1 ||
    /[^A-Za-z0-9+/]/.test(core)
  ) {
    throw new Error(
      `expected base64 string for bytes field, got ${JSON.stringify(value)}`,
    );
  }
  const out = new Uint8Array(Math.floor((core.length * 6) / 8));
  let buffer = 0;
  let bits = 0;
  let index = 0;
  for (let i = 0; i < core.length; i++) {
    buffer = (buffer << 6) | base64Value(core.charCodeAt(i));
    bits += 6;
    if (bits >= 8) {
      bits -= 8;
      out[index++] = (buffer >> bits) & 0xff;
    }
  }
  return out;
}

// Encodes a bytes field into its base64 alias form. A string value
// already is the alias form (hand-built objects) and passes through;
// Uint8Array/ArrayBuffer/number[] values encode with canonical
// padding, matching Jackson and Go's encoding/json output.
export function bytesToAlias(value: unknown): string {
  if (typeof value === "string") {
    return value;
  }
  const bytes =
    value instanceof Uint8Array
      ? value
      : value instanceof ArrayBuffer
        ? new Uint8Array(value)
        : Array.isArray(value)
          ? toBytes(value)
          : undefined;
  if (!bytes) {
    throw new Error(`expected bytes for alias encoding, got ${typeof value}`);
  }
  let out = "";
  for (let i = 0; i < bytes.length; i += 3) {
    const a = bytes[i];
    const hasB = i + 1 < bytes.length;
    const hasC = i + 2 < bytes.length;
    const b = hasB ? bytes[i + 1] : 0;
    const c = hasC ? bytes[i + 2] : 0;
    out += BASE64_ALPHABET[a >> 2];
    out += BASE64_ALPHABET[((a & 3) << 4) | (b >> 4)];
    out += hasB ? BASE64_ALPHABET[((b & 15) << 2) | (c >> 6)] : "=";
    out += hasC ? BASE64_ALPHABET[c & 63] : "=";
  }
  return out;
}

export function mapValues<V>(
  record: unknown,
  // eslint-disable-next-line @typescript-eslint/no-explicit-any
  mapping: (v: any) => V,
): Record<string, V> {
  if (!isPlainObject(record)) {
    return {};
  }
  return Object.entries(record).reduce(
    (acc, [key, value]) => {
      if (isUnsafeKey(key)) {
        return acc;
      }
      acc[key] = mapping(value);
      return acc;
    },
    {} as Record<string, V>,
  );
}
