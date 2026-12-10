"use client";

import { ChevronDownIcon } from "lucide-react";
import { useState } from "react";

import { Button } from "@harbinger/ui/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuLabel,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuTrigger,
} from "@harbinger/ui/components/ui/dropdown-menu";
import { Spinner } from "@harbinger/ui/components/ui/spinner";
import { toast } from "@harbinger/ui/components/ui/toast";

import type { Stage } from "@/lib/sales";

import { moveDeal } from "../../actions";

// A deal's stage, from its page: the button names the stage it's at, and its menu moves it to another of its
// pipeline's. The page is drawn again once it's moved; a refusal is a toast, and it stays where it was.
export function StageMenu({
  workspaceId,
  dealId,
  stage,
  stages,
}: {
  workspaceId: string;
  dealId: string;
  stage: string;
  stages: readonly Stage[];
}) {
  const [pending, setPending] = useState(false);
  const current = stages.find((s) => s.key === stage)?.label ?? stage;

  async function move(to: string) {
    if (to === stage) {
      return;
    }
    setPending(true);
    const res = await moveDeal(workspaceId, dealId, to);
    setPending(false);
    if (res.ok) {
      toast.add({ title: `Moved to ${stages.find((s) => s.key === to)?.label ?? to}`, type: "success" });
    } else {
      toast.add({ title: "The deal wasn't moved", description: res.message, type: "error" });
    }
  }

  return (
    <DropdownMenu>
      <DropdownMenuTrigger
        render={<Button variant="outline" size="sm" disabled={pending} aria-label={`Stage: ${current}. Move`} />}
      >
        {pending && <Spinner aria-hidden />}
        {current}
        <ChevronDownIcon aria-hidden data-icon="inline-end" />
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="min-w-44">
        <DropdownMenuGroup>
          <DropdownMenuLabel>Move to</DropdownMenuLabel>
          <DropdownMenuRadioGroup value={stage} onValueChange={(v) => typeof v === "string" && void move(v)}>
            {stages.map((s) => (
              <DropdownMenuRadioItem key={s.key} value={s.key} closeOnClick>
                {s.label}
              </DropdownMenuRadioItem>
            ))}
          </DropdownMenuRadioGroup>
        </DropdownMenuGroup>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
