"use client";

import { CircleAlertIcon } from "lucide-react";

import { FormField } from "@harbinger/ui/components/form-field";
import { Alert, AlertDescription, AlertTitle } from "@harbinger/ui/components/ui/alert";
import { Button } from "@harbinger/ui/components/ui/button";
import { Input } from "@harbinger/ui/components/ui/input";

// An error that belongs to no one field, over the form: the request failed, with the ID support asks for. A field's
// own error goes on the field (FormField's error).
export default function AlertFormError() {
  return (
    <form className="flex w-full max-w-md flex-col gap-6" onSubmit={(e) => e.preventDefault()}>
      <Alert variant="destructive">
        <CircleAlertIcon />
        <AlertTitle>The workspace couldn&apos;t be renamed</AlertTitle>
        <AlertDescription>
          Something went wrong on our side. Try again in a moment. Request ID: 0193a5c2-7f1e-7c4b
        </AlertDescription>
      </Alert>
      <FormField label="Workspace name">{(control) => <Input {...control} defaultValue="Acme Supply" />}</FormField>
      <div className="flex justify-end border-t pt-6">
        <Button type="submit">Save changes</Button>
      </div>
    </form>
  );
}
