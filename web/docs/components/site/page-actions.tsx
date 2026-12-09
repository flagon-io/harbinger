"use client";

import { CheckIcon, ChevronDownIcon, CopyIcon, FileTextIcon, PencilIcon, XIcon } from "lucide-react";
import { useState } from "react";

import { Button } from "@harbinger/ui/components/ui/button";
import { ButtonGroup } from "@harbinger/ui/components/ui/button-group";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@harbinger/ui/components/ui/dropdown-menu";

// What can be done with a page, at its top: copy it as markdown (for pasting into an agent), and from the menu, view
// it as markdown or edit it on GitHub. Small and quiet, the same height and color as the credits beside it, so the two
// read as one line under the title.
const quiet = "text-muted-foreground hover:text-foreground aria-expanded:text-foreground";

export function PageActions({ markdownUrl, editUrl }: { markdownUrl: string; editUrl: string }) {
  const [copy, setCopy] = useState<"idle" | "copied" | "failed">("idle");
  const copyPage = async () => {
    try {
      const res = await fetch(markdownUrl);
      if (!res.ok) throw new Error(`${res.status}`);
      await navigator.clipboard.writeText(await res.text());
      setCopy("copied");
    } catch {
      setCopy("failed");
    }
    setTimeout(() => setCopy("idle"), 2000);
  };
  return (
    <ButtonGroup>
      <Button variant="outline" size="sm" className={quiet} onClick={copyPage}>
        {copy === "copied" ? (
          <CheckIcon data-icon="inline-start" />
        ) : copy === "failed" ? (
          <XIcon data-icon="inline-start" />
        ) : (
          <CopyIcon data-icon="inline-start" />
        )}
        <span aria-live="polite">
          {copy === "copied" ? "Copied" : copy === "failed" ? "Couldn't copy" : "Copy page"}
        </span>
      </Button>
      <DropdownMenu>
        <DropdownMenuTrigger
          render={<Button variant="outline" size="icon-sm" className={quiet} aria-label="More page actions" />}
        >
          <ChevronDownIcon />
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end">
          <DropdownMenuItem render={<a href={markdownUrl} />}>
            <FileTextIcon /> View as markdown
          </DropdownMenuItem>
          <DropdownMenuItem render={<a href={editUrl} />}>
            <PencilIcon /> Edit on GitHub
          </DropdownMenuItem>
        </DropdownMenuContent>
      </DropdownMenu>
    </ButtonGroup>
  );
}
