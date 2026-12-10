import { type Contact, type ContactKind, contactLine } from "@/lib/contacts";
import type { Customer } from "@/lib/customers";

/** A record as a picker offers it: its ID, its name and a line that tells two of the same name apart. */
export type Choice = { id: string; name: string; line: string; kind: ContactKind };

/** A contact as a picker offers it. */
export function contactChoice(c: Contact): Choice {
  return { id: c.id, name: c.name, line: contactLine(c), kind: c.kind };
}

/** A customer as a picker offers it. */
export function customerChoice(c: Customer): Choice {
  return { id: c.id, name: c.name, line: c.kind === "person" ? "Person" : "Organization", kind: c.kind };
}
