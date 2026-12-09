"use client";

import { type FormEvent, useState } from "react";

import { FormField } from "@harbinger/ui/components/form-field";
import { Button } from "@harbinger/ui/components/ui/button";
import { Input } from "@harbinger/ui/components/ui/input";
import {
  Popover,
  PopoverContent,
  PopoverHeader,
  PopoverTitle,
  PopoverTrigger,
} from "@harbinger/ui/components/ui/popover";

// A one-field edit in place: it closes on save, and focus goes back to the button.
export default function PopoverForm() {
  const [open, setOpen] = useState(false);
  const [label, setLabel] = useState("Spring planning");
  function save(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    setLabel(String(new FormData(e.currentTarget).get("label") ?? label));
    setOpen(false);
  }
  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger render={<Button variant="outline" />}>Rename “{label}”</PopoverTrigger>
      <PopoverContent>
        <PopoverHeader>
          <PopoverTitle>Rename record</PopoverTitle>
        </PopoverHeader>
        <form onSubmit={save} className="flex flex-col gap-4">
          <FormField label="Name">{(control) => <Input {...control} name="label" defaultValue={label} />}</FormField>
          <Button type="submit" size="sm" className="self-end">
            Save
          </Button>
        </form>
      </PopoverContent>
    </Popover>
  );
}
