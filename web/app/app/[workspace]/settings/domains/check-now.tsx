"use client";

import { RefreshCwIcon } from "lucide-react";
import { useState } from "react";

import { LocalTime } from "@harbinger/ui/components/local-time";
import { StatusBadge } from "@harbinger/ui/components/status-badge";
import { Button } from "@harbinger/ui/components/ui/button";
import { Spinner } from "@harbinger/ui/components/ui/spinner";

import { FailedAlert } from "@/app/(account)/settings/_settings/failed-alert";
import type { Domain } from "@/lib/api";
import { type DomainCheck, domainCheckSentence } from "@/lib/connection-checks";

import { Announce } from "../_settings/connection-steps";
import { checkDomain } from "./actions";

// Checking a verified domain's record now, for owners and admins: what the check found, explained, and announced.
// Found ends any failing of its checks; missing counts nothing, the daily checks alone doing that.
export function CheckNow({ workspaceId, domain, titleId }: { workspaceId: string; domain: Domain; titleId: string }) {
  const [pending, setPending] = useState(false);
  const [check, setCheck] = useState<DomainCheck>();
  const [failed, setFailed] = useState<{ message: string; requestId?: string }>();
  return (
    <div className="mt-2 flex flex-col gap-2">
      <div className="flex flex-wrap items-center gap-2">
        <Button
          variant="outline"
          size="sm"
          id={`check-${domain.id}`}
          aria-labelledby={`check-${domain.id} ${titleId}`}
          disabled={pending}
          onClick={async () => {
            setPending(true);
            setFailed(undefined);
            const res = await checkDomain(workspaceId, domain.id);
            setPending(false);
            if (res.ok) {
              setCheck(res.check);
            } else {
              setCheck(undefined);
              setFailed(res);
            }
          }}
        >
          {pending ? <Spinner aria-hidden /> : <RefreshCwIcon aria-hidden data-icon="inline-start" />}
          Check now
        </Button>
        {domain.checked_at && !check && (
          <span className="text-sm text-muted-foreground">
            Last checked <LocalTime value={domain.checked_at} />
          </span>
        )}
      </div>
      <FailedAlert title="It wasn't checked" message={failed?.message} requestId={failed?.requestId} />
      {check && (
        <div className="flex flex-col gap-1 text-sm">
          <p className="flex flex-wrap items-center gap-2">
            {check.result === "found" ? (
              <StatusBadge tone="live">Record found</StatusBadge>
            ) : check.result === "missing" ? (
              <StatusBadge tone="failed">Record missing</StatusBadge>
            ) : (
              <StatusBadge tone="pending">DNS didn&apos;t answer</StatusBadge>
            )}
            <span className="text-muted-foreground">
              Checked <LocalTime value={check.checked_at} />
            </span>
          </p>
          <p>{check.message}</p>
          {check.fix && (
            <p>
              <span className="font-medium">To fix:</span> {check.fix}
            </p>
          )}
          <Announce text={domainCheckSentence(domain.unicode, check)} />
        </div>
      )}
    </div>
  );
}
