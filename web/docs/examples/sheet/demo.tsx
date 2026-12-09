"use client";

import { FormField } from "@harbinger/ui/components/form-field";
import { Button } from "@harbinger/ui/components/ui/button";
import { FieldGroup } from "@harbinger/ui/components/ui/field";
import { Input } from "@harbinger/ui/components/ui/input";
import {
  Sheet,
  SheetClose,
  SheetContent,
  SheetDescription,
  SheetFooter,
  SheetHeader,
  SheetTitle,
  SheetTrigger,
} from "@harbinger/ui/components/ui/sheet";
import { Textarea } from "@harbinger/ui/components/ui/textarea";

// A record edited beside the list it's in, the list still showing behind.
export default function SheetDemo() {
  return (
    <Sheet>
      <SheetTrigger render={<Button variant="outline" />}>Edit contact</SheetTrigger>
      <SheetContent>
        <SheetHeader>
          <SheetTitle>Edit contact</SheetTitle>
          <SheetDescription>Sam Rivera, at Acme Supply.</SheetDescription>
        </SheetHeader>
        <FieldGroup className="px-4">
          <FormField label="Name">{(control) => <Input {...control} defaultValue="Sam Rivera" />}</FormField>
          <FormField label="Email">
            {(control) => <Input {...control} type="email" defaultValue="sam@acme.example" />}
          </FormField>
          <FormField label="Notes">{(control) => <Textarea {...control} rows={4} />}</FormField>
        </FieldGroup>
        <SheetFooter>
          <SheetClose render={<Button />}>Save changes</SheetClose>
          <SheetClose render={<Button variant="outline" />}>Cancel</SheetClose>
        </SheetFooter>
      </SheetContent>
    </Sheet>
  );
}
