"use client";

import { Building2Icon } from "lucide-react";
import { useRef, useState } from "react";

import { Button } from "@harbinger/ui/components/ui/button";
import { Spinner } from "@harbinger/ui/components/ui/spinner";
import { toast } from "@harbinger/ui/components/ui/toast";

import { makeCustomer } from "../actions";

// Making this contact a customer, in one step: the customer is held by the contact and named as it is, and its page
// opens, for its places and the people who act for it. One Idempotency-Key for the button's life, so a double click
// or a retry makes one customer.
export function MakeCustomer({
  slug,
  workspaceId,
  contactId,
  variant = "outline",
}: {
  slug: string;
  workspaceId: string;
  contactId: string;
  variant?: "outline" | "default";
}) {
  const key = useRef<string>(null);
  const [pending, setPending] = useState(false);

  async function make() {
    key.current ??= crypto.randomUUID();
    setPending(true);
    // On success the action goes on to the customer's page; only what went wrong comes back.
    const res = await makeCustomer(slug, workspaceId, contactId, key.current);
    setPending(false);
    if (!res.ok) {
      toast.add({ title: "The customer wasn't made", description: res.message, type: "error" });
    }
  }

  return (
    <Button size="sm" variant={variant} disabled={pending} onClick={make}>
      {pending ? <Spinner aria-hidden /> : <Building2Icon aria-hidden data-icon="inline-start" />}
      Make a customer
    </Button>
  );
}
