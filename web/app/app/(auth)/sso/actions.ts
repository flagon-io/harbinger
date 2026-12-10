"use server";

import { formValues } from "@/lib/forms";
import { fieldErrors } from "@/lib/session";
import { startSSO } from "@/lib/sso-start";

/** The /sso form's answer: where the browser goes next (the provider), or what went wrong, with what was typed. */
export type SSOFormState = {
  redirectTo?: string;
  message?: string;
  errors?: Record<string, string>;
  values?: Record<string, string>;
};

/**
 * Starts single sign-on for an address: its domain's workspace's (POST /sso-sign-ins). Answers where the browser goes,
 * the provider, for the page to navigate there itself: a form's redirect to another origin is blocked by form-action
 * 'self'. No single sign-on for the address is the API's 404, and its words say what to do instead.
 */
export async function startForEmail(_: SSOFormState, form: FormData): Promise<SSOFormState> {
  const values = formValues(form, "email");
  const res = await startSSO({ email: values.email });
  if (!res.ok) {
    return { values, message: res.error.message, errors: fieldErrors(res.error) };
  }
  return { redirectTo: res.data };
}
