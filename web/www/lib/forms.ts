// What the forms share, kept free of Next.js so node --test runs it as it is.

/**
 * The fields a form sent, trimmed, by name: handed back with a failed submit, so the form shows what was typed rather
 * than blanking it (React resets a form's uncontrolled fields after its action). Never a password.
 */
export function formValues(form: FormData, ...names: string[]): Record<string, string> {
  const out: Record<string, string> = {};
  for (const name of names) {
    const value = form.get(name);
    out[name] = typeof value === "string" ? value.trim() : "";
  }
  return out;
}

/**
 * What a form shows above its button, rather than on a field. Each error the API names a field for is shown on that
 * field; the message is the form's only when no field is at fault (a wrong password, an API that's down), so the
 * same problem is never said twice. An error for a field the form doesn't show still reaches the person, here.
 */
export function formMessage(
  state: { message?: string; errors?: Record<string, string> },
  fields: readonly string[],
): string | undefined {
  const errors = state.errors ?? {};
  const elsewhere = Object.keys(errors)
    .filter((field) => !fields.includes(field) && !fields.includes(field.split(".")[0]))
    .map((field) => errors[field]);
  if (elsewhere.length > 0) {
    return elsewhere.join(" ");
  }
  return Object.keys(errors).length > 0 ? undefined : state.message;
}

/**
 * A field's error, shown on the field: its own, or the first of its items' (scopes.1, as the API names a list's item
 * by its dot path), since a list is one control on the form.
 */
export function errorFor(errors: Record<string, string> | undefined, field: string): string | undefined {
  if (!errors) {
    return undefined;
  }
  return errors[field] ?? Object.entries(errors).find(([name]) => name.startsWith(`${field}.`))?.[1];
}

/** The form field a submit's Idempotency-Key travels in, from the browser to the action that calls the API. */
export const IDEMPOTENCY_FIELD = "idempotency_key";

/**
 * The Idempotency-Key for a submit: the last one while what's sent is the same, so a retry after a lost answer (or a
 * double click) is the same operation to the API; a new one once it changes, since a key is bound to its request.
 * `body` is what's sent, as text; it's compared in the browser and goes nowhere else.
 */
export function idempotencyKey(
  last: { body: string; key: string } | null,
  body: string,
  make: () => string,
): { body: string; key: string } {
  return last && last.body === body ? last : { body, key: make() };
}

/** What a form sends, as text to compare, without its key. */
export function formBody(form: FormData): string {
  return JSON.stringify(
    [...form.entries()].filter(([name, value]) => name !== IDEMPOTENCY_FIELD && typeof value === "string"),
  );
}

/** The Idempotency-Key header to send the API, when the form sent a usable key: up to 255 printable characters. */
export function idempotencyHeader(value: FormDataEntryValue | null): Record<string, string> {
  return typeof value === "string" && /^[\x21-\x7e]{1,255}$/.test(value) ? { "Idempotency-Key": value } : {};
}
