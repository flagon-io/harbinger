"use client";

import { FileTextIcon, XIcon } from "lucide-react";

import {
  Attachment,
  AttachmentAction,
  AttachmentActions,
  AttachmentContent,
  AttachmentDescription,
  AttachmentMedia,
  AttachmentTitle,
} from "@harbinger/ui/components/ui/attachment";

// A file attached to a message being written: what it is, and a way to take it off.
export default function AttachmentDemo() {
  return (
    <Attachment>
      <AttachmentMedia>
        <FileTextIcon aria-hidden />
      </AttachmentMedia>
      <AttachmentContent>
        <AttachmentTitle>Supplier agreement.pdf</AttachmentTitle>
        <AttachmentDescription>PDF · 284 KB</AttachmentDescription>
      </AttachmentContent>
      <AttachmentActions>
        <AttachmentAction aria-label="Remove Supplier agreement.pdf" onClick={() => undefined}>
          <XIcon />
        </AttachmentAction>
      </AttachmentActions>
    </Attachment>
  );
}
