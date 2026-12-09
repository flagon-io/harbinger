// The known exceptions (allowlist.json): each a rule on one page, with why it's allowed there. Never a rule everywhere,
// or a page wholesale: an entry that names no page or no rule is refused, as is one without its reason. A rule is an
// axe rule's ID, or one of the structure checks' (structure.ts). An entry that no longer matches anything on its page
// fails the scan of that page, so a fixed exception is taken out rather than left to hide the next one.
import { readFileSync } from "node:fs";
import { join } from "node:path";

export type Exception = {
  /** The page, by its name in the report (pageName): "app /settings", "docs /design-system/components/sidebar". */
  page: string;
  /** The axe rule's ID ("color-contrast"), or the structure check's ("one-main"). */
  rule: string;
  /** Why it's allowed, for whoever reviews it: what's wrong, and why it isn't fixed now. */
  reason: string;
};

export const allowlistFile = join(import.meta.dirname, "..", "allowlist.json");

/** The allowlist, checked: every entry names a page and a rule, says why, and appears once. */
export function loadAllowlist(file = allowlistFile): Exception[] {
  const entries = JSON.parse(readFileSync(file, "utf8")) as unknown;
  if (!Array.isArray(entries)) {
    throw new Error("allowlist.json isn't a list");
  }
  const seen = new Set<string>();
  return entries.map((entry, i) => {
    const { page, rule, reason, ...rest } = entry as Record<string, unknown>;
    const where = `allowlist.json's entry ${i + 1}`;
    if (Object.keys(rest).length > 0) {
      throw new Error(`${where} has fields it shouldn't: ${Object.keys(rest).join(", ")}`);
    }
    if (typeof page !== "string" || !/^(www|app|docs) \//.test(page)) {
      throw new Error(`${where} names no page: "www /route", "app /route" or "docs /route"`);
    }
    if (typeof rule !== "string" || !/^[a-z0-9-]+$/.test(rule)) {
      throw new Error(`${where} names no rule`);
    }
    if (typeof reason !== "string" || reason.trim().length < 20) {
      throw new Error(`${where} doesn't say why`);
    }
    const key = `${page}\0${rule}`;
    if (seen.has(key)) {
      throw new Error(`${where} repeats an earlier one: ${page}, ${rule}`);
    }
    seen.add(key);
    return { page, rule, reason };
  });
}
