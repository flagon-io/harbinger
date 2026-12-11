"use client";

import { CheckIcon } from "lucide-react";
import { useRef, useState } from "react";

import { FailedAlert } from "@/app/(account)/settings/_settings/failed-alert";
import { Button } from "@harbinger/ui/components/ui/button";
import { Spinner } from "@harbinger/ui/components/ui/spinner";

import type { WriteResult } from "@/app/[workspace]/(workspace)/(field-service)/_routes/write-result";
import { applyPlan } from "../actions";

// Applying a preview: the day planned again with its choices, this time giving each visit placed its technician, its
// place in their day and its time; then the page goes on to the plan applied. One key for every retry, so a double
// click or a lost answer applies once.
export function ApplyPlan({ slug, workspaceId, planId }: { slug: string; workspaceId: string; planId: string }) {
  const [pending, setPending] = useState(false);
  const [result, setResult] = useState<WriteResult>();
  const key = useRef<string | null>(null);
  const failed = result && !result.ok ? result : undefined;
  return (
    <div className="flex flex-col gap-3">
      <FailedAlert title="The plan wasn't applied" message={failed?.message} requestId={failed?.requestId} />
      <div>
        <Button
          type="button"
          disabled={pending}
          onClick={async () => {
            key.current ??= crypto.randomUUID();
            setPending(true);
            const out = await applyPlan(slug, workspaceId, planId, key.current);
            setPending(false);
            setResult(out);
          }}
        >
          {pending ? <Spinner aria-hidden /> : <CheckIcon aria-hidden data-icon="inline-start" />}
          Apply
        </Button>
      </div>
    </div>
  );
}
