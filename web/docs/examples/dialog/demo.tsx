"use client";

import { type FormEvent, useState } from "react";

import { FormField } from "@harbinger/ui/components/form-field";
import { Button } from "@harbinger/ui/components/ui/button";
import {
  Dialog,
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "@harbinger/ui/components/ui/dialog";
import { FieldGroup } from "@harbinger/ui/components/ui/field";
import { Input } from "@harbinger/ui/components/ui/input";

// A short form in a dialog: it closes once the save has worked, never before.
export default function DialogDemo() {
  const [open, setOpen] = useState(false);
  function save(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    setOpen(false);
  }
  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger render={<Button variant="outline" />}>Rename workspace</DialogTrigger>
      <DialogContent className="sm:max-w-md">
        <form onSubmit={save} className="flex flex-col gap-6">
          <DialogHeader>
            <DialogTitle>Rename workspace</DialogTitle>
            <DialogDescription>Everyone in the workspace sees the new name at once.</DialogDescription>
          </DialogHeader>
          <FieldGroup>
            <FormField label="Name">
              {(control) => <Input {...control} defaultValue="Acme Supply" required />}
            </FormField>
            <FormField label="Address" description="Lowercase letters, numbers and hyphens.">
              {(control) => <Input {...control} defaultValue="acme-supply" required />}
            </FormField>
          </FieldGroup>
          <DialogFooter>
            <DialogClose render={<Button type="button" variant="outline" />}>Cancel</DialogClose>
            <Button type="submit">Save changes</Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}
