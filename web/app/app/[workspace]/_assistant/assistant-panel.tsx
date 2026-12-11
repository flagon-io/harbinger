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
import { tapHeight } from "@harbinger/ui/lib/tap";
import { cn } from "@harbinger/ui/lib/utils";

import { useCommands } from "../_palette/commands";
import { AssistantChat } from "./assistant-chat";

/**
 * The header's Ask button, on every workspace page, and the panel it opens: a dialog at the side of the page, titled
 * Ask, its focus moving to the message box as it opens and back to what opened it as it closes (Escape closes it). The
 * command palette's Ask AI opens it too, with its question (CommandsProvider): the chat sends it as a new
 * conversation. Only where the workspace's members have the assistant: the layout leaves it out otherwise.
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
  const { askOpen, setAskOpen, askRequest, takeAskRequest } = useCommands();
  return (
    <Sheet open={askOpen} onOpenChange={(open) => setAskOpen(open)}>
      <SheetTrigger render={<Button variant="ghost" size="sm" className={cn("me-1", tapHeight)} />}>
        <SparklesIcon aria-hidden="true" />
        Ask
      </SheetTrigger>
      <SheetContent side="right" initialFocus={input} className="w-full gap-0 data-[side=right]:sm:max-w-md">
        <SheetHeader className="border-b pe-12">
          <SheetTitle>Ask</SheetTitle>
          <SheetDescription>Help getting set up, and answers about how Harbinger works.</SheetDescription>
        </SheetHeader>
        <AssistantChat
          slug={slug}
          workspaceId={workspaceId}
          role={role}
          inputRef={input}
          request={askRequest}
          onRequestTaken={takeAskRequest}
          className="flex-1 p-4"
        />
      </SheetContent>
    </Sheet>
  );
}
