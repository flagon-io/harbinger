"use client";

import { useState } from "react";

import { ConfirmButton } from "@harbinger/ui/components/confirm-button";
import { Button } from "@harbinger/ui/components/ui/button";
import { Spinner } from "@harbinger/ui/components/ui/spinner";
import { toast } from "@harbinger/ui/components/ui/toast";

import type { Domain } from "@/lib/api";
import { isVerified } from "@/lib/domains";

import { removeDomain, verifyDomain } from "./actions";

// What an owner can do with one domain, from its row (named by the row's title, titleId): verify it, once its record
// is published, and remove it, which frees it for another workspace to verify.
export function DomainActions({
  workspaceId,
  domain,
  titleId,
}: {
  workspaceId: string;
  domain: Domain;
  titleId: string;
}) {
  const [checking, setChecking] = useState(false);
  const verified = isVerified(domain);
  return (
    <>
      {!verified && (
        <Button
          variant="outline"
          size="sm"
          id={`verify-${domain.id}`}
          aria-labelledby={`verify-${domain.id} ${titleId}`}
          disabled={checking}
          onClick={async () => {
            setChecking(true);
            const res = await verifyDomain(workspaceId, domain.id, crypto.randomUUID());
            setChecking(false);
            toast.add(
              res.ok
                ? { title: `${domain.domain} is verified`, type: "success" }
                : { title: `${domain.domain} isn't verified yet`, description: res.message, type: "error" },
            );
          }}
        >
          {checking && <Spinner aria-hidden />}
          Verify
        </Button>
      )}
      <ConfirmButton
        label="Remove"
        variant="ghost"
        id={`remove-${domain.id}`}
        ariaLabelledBy={`remove-${domain.id} ${titleId}`}
        title={`Remove ${domain.domain}?`}
        description={
          verified
            ? "It's no longer verified for this workspace, and another workspace may verify it. Its record can be taken down."
            : "Its record can be taken down. You can add the domain again later, with a new record."
        }
        confirm="Remove domain"
        action={async () => {
          const res = await removeDomain(workspaceId, domain.id);
          return res.ok ? undefined : res;
        }}
        onConfirmed={() => {
          toast.add({ title: `${domain.domain} is removed`, type: "success" });
          document.getElementById("domains")?.focus();
        }}
      />
    </>
  );
}
