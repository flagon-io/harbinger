"use client";

import { useState } from "react";

import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@harbinger/ui/components/ui/alert-dialog";
import { Button } from "@harbinger/ui/components/ui/button";
import { Input } from "@harbinger/ui/components/ui/input";

// Opened from code, not a trigger: asked only when there's something to lose.
export default function AlertDialogControlled() {
  const [draft, setDraft] = useState("");
  const [asking, setAsking] = useState(false);
  const [closed, setClosed] = useState(false);
  if (closed) {
    return (
      <Button variant="outline" onClick={() => setClosed(false)}>
        Open the note again
      </Button>
    );
  }
  return (
    <div className="flex w-full max-w-sm items-center gap-2">
      <Input
        aria-label="Note"
        placeholder="Type a note, then close"
        value={draft}
        onChange={(e) => setDraft(e.target.value)}
      />
      <Button variant="outline" onClick={() => (draft ? setAsking(true) : setClosed(true))}>
        Close
      </Button>
      <AlertDialog open={asking} onOpenChange={setAsking}>
        <AlertDialogContent size="sm">
          <AlertDialogHeader>
            <AlertDialogTitle>Discard this note?</AlertDialogTitle>
            <AlertDialogDescription>It hasn&apos;t been saved.</AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>Keep it</AlertDialogCancel>
            <AlertDialogAction
              onClick={() => {
                setDraft("");
                setAsking(false);
                setClosed(true);
              }}
            >
              Discard
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </div>
  );
}
