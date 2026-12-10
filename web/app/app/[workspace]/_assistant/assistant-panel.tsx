"use client";

import { SparklesIcon } from "lucide-react";
import { useRef } from "react";

import { Button } from "@harbinger/ui/components/ui/button";
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
  SheetTrigger,
} from "@harbinger/ui/components/ui/sheet";

import { AssistantChat } from "./assistant-chat";

/**
 * The header's Ask button, on every workspace page, and the panel it opens: a dialog at the side of the page, titled
 * Ask, its focus moving to the message box as it opens and back to the button as it closes (Escape closes it). Only
 * where the workspace's members have the assistant: the layout leaves it out otherwise.
 */
export function AssistantPanel({
  slug,
  workspaceId,
  role,
}: {
  slug: string;
  workspaceId: string;
  role: "owner" | "admin" | "member";
}) {
  const input = useRef<HTMLTextAreaElement>(null);
  return (
    <Sheet>
      <SheetTrigger render={<Button variant="ghost" size="sm" className="me-1" />}>
        <SparklesIcon aria-hidden="true" />
        Ask
      </SheetTrigger>
      <SheetContent side="right" initialFocus={input} className="w-full gap-0 data-[side=right]:sm:max-w-md">
        <SheetHeader className="border-b pe-12">
          <SheetTitle>Ask</SheetTitle>
          <SheetDescription>Help getting set up, and answers about how Harbinger works.</SheetDescription>
        </SheetHeader>
        <AssistantChat slug={slug} workspaceId={workspaceId} role={role} inputRef={input} className="flex-1 p-4" />
      </SheetContent>
    </Sheet>
  );
}
