// The web apps' server-side logs: JSON on stdout, one line per event, shaped as the API's are (log/slog's JSON):
// time (UTC, RFC 3339 with milliseconds), level, msg, the environment and the build, and a request's request_id when
// there is one. Constant messages, the data in fields. Never a secret, never personal data, never a raw path or query
// string: a request is named by its route's template.

export type Level = "DEBUG" | "INFO" | "WARN" | "ERROR";
export type Fields = Record<string, unknown>;

// The console's own log, kept once for the whole process, before jsonConsole replaces it: the server may load this
// module more than once (each bundle its own copy), and a copy loaded after the replacement must still write the line
// itself, never wrap it in another.
const original = Symbol.for("harbinger.log.write");
const store = globalThis as typeof globalThis & { [original]?: (line: string) => void };
const write = (store[original] ??= console.log.bind(console));

// Terminal colors, which Next's own messages carry: a log line is read by machines, not a terminal.
// eslint-disable-next-line no-control-regex
const ansi = /\u001b\[[0-9;]*[A-Za-z]/g;

/** One log line: time, level and msg first, then the environment, the build and the event's own fields. */
export function logLine(
  level: Level,
  msg: string,
  fields: Fields = {},
  env: Record<string, string | undefined> = process.env,
  now: Date = new Date(),
): string {
  const line: Fields = { time: now.toISOString(), level, msg };
  if (env.APP_ENV) line.env = env.APP_ENV;
  if (env.VERSION) line.version = env.VERSION;
  for (const [key, value] of Object.entries(fields)) {
    if (value !== undefined && !(key in line)) line[key] = value;
  }
  return JSON.stringify(line, (_key, value: unknown) => (value instanceof Error ? errorText(value) : value));
}

/** Writes one log line to stdout. */
export function log(level: Level, msg: string, fields: Fields = {}): void {
  write(logLine(level, msg, fields));
}

function errorText(err: Error): string {
  return `${err.name}: ${err.message}`;
}

/**
 * A console call as a log line's message and fields: the strings and numbers make the message, the first Error is its
 * `error` and `stack`, and anything else is added to the message as JSON.
 */
export function consoleFields(args: readonly unknown[]): { msg: string; fields: Fields } {
  const parts: string[] = [];
  const fields: Fields = {};
  for (const arg of args) {
    if (arg instanceof Error) {
      if (fields.error === undefined) {
        fields.error = errorText(arg);
        if (arg.stack) fields.stack = arg.stack;
        const digest = (arg as { digest?: unknown }).digest;
        if (typeof digest === "string") fields.digest = digest;
      }
    } else if (typeof arg === "string") {
      parts.push(arg);
    } else {
      let text: string;
      try {
        text = typeof arg === "object" && arg !== null ? JSON.stringify(arg) : String(arg);
      } catch {
        text = String(arg);
      }
      parts.push(text);
    }
  }
  let msg = parts.join(" ").replace(ansi, "").trim();
  if (!msg) msg = fields.error === undefined ? "log" : "error";
  return { msg, fields };
}

/**
 * Makes every console call on this server a JSON log line on stdout, Next's own included, so nothing it or a library
 * prints is a bare, multi-line message. Called once, as the server starts (instrumentation).
 */
export function jsonConsole(): void {
  const levels: Record<"debug" | "log" | "info" | "warn" | "error", Level> = {
    debug: "DEBUG",
    log: "INFO",
    info: "INFO",
    warn: "WARN",
    error: "ERROR",
  };
  for (const [method, level] of Object.entries(levels) as [keyof typeof levels, Level][]) {
    console[method] = (...args: unknown[]) => {
      const { msg, fields } = consoleFields(args);
      log(level, msg, fields);
    };
  }
}

/** A header's value from a request's headers, as Next hands them to onRequestError. */
export function headerValue(headers: Record<string, string | string[] | undefined>, name: string): string | undefined {
  const value = headers[name.toLowerCase()];
  return Array.isArray(value) ? value[0] : value;
}
