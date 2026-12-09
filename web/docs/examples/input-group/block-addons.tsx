"use client";

import { useState } from "react";

import { FormField } from "@harbinger/ui/components/form-field";
import {
  InputGroup,
  InputGroupAddon,
  InputGroupButton,
  InputGroupText,
  InputGroupTextarea,
} from "@harbinger/ui/components/ui/input-group";

const limit = 280;

// A note with its count and its button below it, in the same box.
export default function InputGroupBlockAddons() {
  const [note, setNote] = useState("");
  return (
    <div className="w-full max-w-md">
      <FormField label="Add a note">
        {(control) => (
          <InputGroup>
            <InputGroupTextarea
              {...control}
              value={note}
              maxLength={limit}
              onChange={(e) => setNote(e.target.value)}
              placeholder="What happened on this record?"
            />
            <InputGroupAddon align="block-end">
              <InputGroupText className="text-xs">
                {note.length} of {limit}
              </InputGroupText>
              <InputGroupButton variant="default" size="sm" className="ms-auto" disabled={!note.trim()}>
                Post
              </InputGroupButton>
            </InputGroupAddon>
          </InputGroup>
        )}
      </FormField>
    </div>
  );
}
