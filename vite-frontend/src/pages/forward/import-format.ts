import {
  isValidForwardTargetAddress,
  isValidForwardTargetAddressList,
} from "./address.ts";

export interface NyImportItem {
  dest: string[];
  listen_port: number | null;
  name: string;
}

export interface ParsedPipeImportLine {
  remoteAddr: string;
  name: string;
  inPort: number | null;
  error?: string;
}

export interface ParsedNyImportLine {
  /** Raw input fragment, trimmed — shown in the import result list. */
  line: string;
  /** 1-based line in the original input where the fragment starts. */
  startLine: number;
  /** 1-based line where the fragment ends (equal to startLine for one-liners). */
  endLine: number;
  /** 1-based order among fragments that start on the same line, when > 1. */
  ordinal?: number;
  parsed?: NyImportItem;
  error?: string;
}

const getAliasField = (
  item: Record<string, unknown>,
  aliases: string[],
): unknown => {
  for (const alias of aliases) {
    if (Object.prototype.hasOwnProperty.call(item, alias)) {
      return item[alias];
    }
  }

  return undefined;
};

const normalizeDestList = (value: unknown): string[] | null => {
  if (Array.isArray(value)) {
    const normalized = value.map((itemValue) =>
      typeof itemValue === "string" ? itemValue.trim() : "",
    );

    if (normalized.some((itemValue) => itemValue === "")) {
      return null;
    }

    return normalized;
  }

  if (typeof value === "string") {
    const normalized = value
      .split(",")
      .map((itemValue) => itemValue.trim())
      .filter((itemValue) => itemValue !== "");

    return normalized.length > 0 ? normalized : null;
  }

  return null;
};

const normalizeListenPort = (value: unknown): number | null | undefined => {
  if (value === undefined || value === null || value === "") {
    return null;
  }

  if (typeof value === "number") {
    return Number.isInteger(value) ? value : undefined;
  }

  if (typeof value === "string") {
    const trimmed = value.trim();

    if (!trimmed) {
      return null;
    }

    if (!/^\d+$/.test(trimmed)) {
      return undefined;
    }

    return Number.parseInt(trimmed, 10);
  }

  return undefined;
};

const isValidListenPort = (value: unknown): value is number => {
  return (
    typeof value === "number" &&
    Number.isFinite(value) &&
    value >= 1 &&
    value <= 65535
  );
};

const validateNyItem = (
  fragment: string,
  value: unknown,
  startLine: number,
  endLine: number,
): ParsedNyImportLine => {
  const base = { line: fragment, startLine, endLine };

  if (!value || typeof value !== "object" || Array.isArray(value)) {
    return { ...base, error: "JSON结构错误" };
  }

  const item = value as Record<string, unknown>;
  const dest = getAliasField(item, ["dest", "dst", "target", "targets"]);
  const listenPortRaw = getAliasField(item, [
    "listen_port",
    "listenPort",
    "port",
    "in_port",
    "inPort",
  ]);
  const name = getAliasField(item, ["name", "forward_name", "forwardName"]);
  const normalizedDest = normalizeDestList(dest);
  const normalizedListenPort = normalizeListenPort(listenPortRaw);

  if (!normalizedDest || normalizedDest.length === 0) {
    return { ...base, error: "dest数组为空或格式错误" };
  }

  if (typeof name !== "string" || name.trim() === "") {
    return { ...base, error: "name不能为空" };
  }

  if (normalizedListenPort === undefined) {
    return { ...base, error: "listen_port格式错误，应为1-65535之间的数字" };
  }

  if (
    normalizedListenPort !== null &&
    !isValidListenPort(normalizedListenPort)
  ) {
    return { ...base, error: "listen_port必须为1-65535之间的数字" };
  }

  const invalid = normalizedDest.find(
    (itemValue) => !isValidForwardTargetAddress(itemValue),
  );

  if (invalid) {
    return { ...base, error: `目标地址格式错误: ${invalid}` };
  }

  return {
    ...base,
    parsed: {
      dest: normalizedDest,
      listen_port: normalizedListenPort,
      name: name.trim(),
    },
  };
};

/**
 * Index just past the "}" that closes the object starting at `start`, or -1
 * when it never closes. Braces inside string literals are ignored, including
 * escaped quotes and backslashes.
 */
const findObjectEnd = (input: string, start: number): number => {
  let depth = 0;
  let inString = false;
  let escaping = false;

  for (let i = start; i < input.length; i += 1) {
    const char = input[i];

    if (escaping) {
      escaping = false;
      continue;
    }

    if (inString) {
      if (char === "\\") {
        escaping = true;
      } else if (char === '"') {
        inString = false;
      }

      continue;
    }

    if (char === '"') {
      inString = true;
      continue;
    }

    if (char === "{") {
      depth += 1;
      continue;
    }

    if (char === "}") {
      depth -= 1;

      if (depth === 0) {
        return i + 1;
      }

      if (depth < 0) {
        return -1;
      }
    }
  }

  return -1;
};

const countNewlines = (text: string): number => {
  let count = 0;

  for (let i = 0; i < text.length; i += 1) {
    if (text[i] === "\n") {
      count += 1;
    }
  }

  return count;
};

const PIPE_PORT_PATTERN = /^\d+$/;

/**
 * Parses one FLYX-BBLB pipe-format line: `remoteAddr|name[|inPort]`.
 * The port is optional (empty means auto assignment), but when present it
 * must be a complete decimal integer in 1-65535. Extra `|` fields and partial
 * numeric input such as `443abc` or `80.9` are rejected.
 */
export const parsePipeImportLine = (line: string): ParsedPipeImportLine => {
  const parts = line.trim().split("|");
  const remoteAddr = (parts[0] ?? "").trim();
  const name = (parts[1] ?? "").trim();
  const base = { remoteAddr, name, inPort: null };

  if (parts.length < 2) {
    return {
      ...base,
      error: "格式错误：需要至少包含目标地址和规则名称",
    };
  }

  if (parts.length > 3) {
    return {
      ...base,
      error: "格式错误：字段过多，应为 目标地址|规则名称|入口端口",
    };
  }

  if (!remoteAddr || !name) {
    return { ...base, error: "目标地址和规则名称不能为空" };
  }

  if (!isValidForwardTargetAddressList(remoteAddr)) {
    return {
      ...base,
      error: "目标地址格式错误，应为 地址:端口 格式，多个地址用逗号分隔",
    };
  }

  const portText = parts.length === 3 ? (parts[2] ?? "").trim() : "";

  if (!portText) {
    return base;
  }

  if (!PIPE_PORT_PATTERN.test(portText)) {
    return {
      ...base,
      error: "入口端口格式错误，应为1-65535之间的数字",
    };
  }

  const port = Number(portText);

  if (!Number.isInteger(port) || port < 1 || port > 65535) {
    return {
      ...base,
      error: "入口端口格式错误，应为1-65535之间的数字",
    };
  }

  return { ...base, inPort: port };
};

/**
 * Parses ny-style import input: one or more JSON objects, either concatenated
 * or separated by any amount of whitespace / newlines. Every non-whitespace
 * fragment that is not a valid object becomes an error entry with its line
 * range, so malformed input can never be dropped silently.
 */
export const parseNyFormatData = (input: string): ParsedNyImportLine[] => {
  const results: ParsedNyImportLine[] = [];
  const total = input.length;
  let index = 0;
  let line = 1;

  while (index < total) {
    // Skip whitespace (including newlines); pure whitespace is never an error.
    while (index < total && /\s/.test(input[index])) {
      if (input[index] === "\n") {
        line += 1;
      }

      index += 1;
    }

    if (index >= total) {
      break;
    }

    if (input[index] === "{") {
      const startLine = line;
      const end = findObjectEnd(input, index);

      if (end < 0) {
        const text = input.slice(index).trim();
        const endLine = startLine + countNewlines(text);

        results.push({
          line: text,
          startLine,
          endLine,
          error: "JSON对象未闭合",
        });
        break;
      }

      const text = input.slice(index, end);
      const endLine = startLine + countNewlines(text);

      line = endLine;
      index = end;

      try {
        const parsed = JSON.parse(text);

        results.push(validateNyItem(text.trim(), parsed, startLine, endLine));
      } catch {
        results.push({
          line: text.trim(),
          startLine,
          endLine,
          error: "JSON解析失败",
        });
      }

      continue;
    }

    // Not a JSON object: collect everything up to the next balanced object (or
    // the end of the input) and report it as one invalid fragment.
    const startLine = line;
    let cursor = index;
    let nextObject = -1;

    while (cursor < total) {
      if (input[cursor] === "{" && findObjectEnd(input, cursor) > 0) {
        nextObject = cursor;
        break;
      }

      cursor += 1;
    }

    const stopAt = nextObject >= 0 ? nextObject : total;
    const rawFragment = input.slice(index, stopAt);
    const text = rawFragment.trim();

    if (text) {
      results.push({
        line: text,
        startLine,
        endLine: startLine + countNewlines(text),
        error: "无法解析的内容",
      });
    }

    // Advance past all whitespace before the next object so its line number
    // stays accurate, while the error fragment's own range ends at its last
    // non-whitespace character instead of the next object's first line.
    line = startLine + countNewlines(rawFragment);
    index = stopAt;

    if (nextObject < 0) {
      break;
    }
  }

  // Several fragments on one line are distinguished by their order.
  const perLine = new Map<number, number>();

  for (const result of results) {
    perLine.set(result.startLine, (perLine.get(result.startLine) ?? 0) + 1);
  }

  const seen = new Map<number, number>();

  for (const result of results) {
    if ((perLine.get(result.startLine) ?? 0) > 1) {
      const next = (seen.get(result.startLine) ?? 0) + 1;

      seen.set(result.startLine, next);
      result.ordinal = next;
    }
  }

  return results;
};

export const convertNyItemToForwardInput = (item: NyImportItem) => {
  return {
    name: item.name.trim(),
    inPort: item.listen_port,
    remoteAddr: item.dest.join(","),
    strategy: "fifo" as const,
  };
};
