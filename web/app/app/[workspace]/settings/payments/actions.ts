"use server";

import { refresh } from "next/cache";

import type { ActionResult } from "@/app/(account)/settings/_settings/action-result";
import { api } from "@/lib/api";
import type { AccountTest, PaymentAccount, Provider } from "@/lib/payments";

import { apiPath } from "@/app/[workspace]/(workspace)/(invoicing)/_invoicing/data";
import { patchHeaders, writeFailure, writeHeaders } from "@/app/[workspace]/(workspace)/(invoicing)/_invoicing/write";

// The workspace's payment provider's changes, for its owners and admins, as the API allows them: connecting one,
// setting its webhook's signing secret, testing it, and disconnecting it. The keys go from the form to the API, which
// seals them; none is ever sent back, and none is logged or kept here.

/** Connects a provider: Stripe with its test keys, or the built-in test provider. */
export async function connectProvider(
  workspaceId: string,
  body: { provider: Provider; secret_key?: string; publishable_key?: string; webhook_secret?: string },
  key: string,
): Promise<ActionResult> {
  const res = await api<PaymentAccount>("POST", apiPath(workspaceId, "payment-accounts"), body, writeHeaders(key));
  if (!res.ok) {
    return writeFailure(res);
  }
  refresh();
  return { ok: true };
}

/** Changes the account's keys: what's sent, its webhook's signing secret among them, against the version shown. */
export async function updateKeys(
  workspaceId: string,
  accountId: string,
  version: number,
  patch: { secret_key?: string; publishable_key?: string; webhook_secret?: string },
  key: string,
): Promise<ActionResult> {
  const res = await api<PaymentAccount>(
    "PATCH",
    apiPath(workspaceId, "payment-accounts", accountId),
    patch,
    patchHeaders(key, version),
  );
  if (!res.ok) {
    return writeFailure(res);
  }
  refresh();
  return { ok: true };
}

/** Tests the account, step by step: its result, or why it didn't run. */
export async function testAccount(
  workspaceId: string,
  accountId: string,
): Promise<(ActionResult & { ok: false }) | { ok: true; test: AccountTest }> {
  const res = await api<AccountTest>(
    "POST",
    apiPath(workspaceId, "payment-accounts", accountId, "tests"),
    undefined,
    writeHeaders(),
  );
  if (!res.ok) {
    return writeFailure(res);
  }
  refresh();
  return { ok: true, test: res.data };
}

/** Disconnects the provider: its methods on file can't be charged until one is connected again. */
export async function disconnectProvider(
  workspaceId: string,
  accountId: string,
  version: number,
): Promise<ActionResult> {
  const res = await api(
    "DELETE",
    apiPath(workspaceId, "payment-accounts", accountId),
    undefined,
    writeHeaders(null, version),
  );
  if (!res.ok) {
    return writeFailure(res);
  }
  refresh();
  return { ok: true };
}
