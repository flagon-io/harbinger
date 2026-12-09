"use client";

import { FileSpreadsheetIcon, FileTextIcon, ImageIcon } from "lucide-react";

import {
  Attachment,
  AttachmentContent,
  AttachmentDescription,
  AttachmentGroup,
  AttachmentMedia,
  AttachmentTitle,
  AttachmentTrigger,
} from "@harbinger/ui/components/ui/attachment";

const files = [
  { name: "Agreement.pdf", meta: "PDF · 284 KB", Icon: FileTextIcon },
  { name: "Price list.xlsx", meta: "Spreadsheet · 41 KB", Icon: FileSpreadsheetIcon },
  { name: "Floor plan.png", meta: "Image · 1.2 MB", Icon: ImageIcon },
];

// A message's files, scrolling sideways when they don't fit; AttachmentTrigger makes each one open it.
export default function AttachmentGroupExample() {
  return (
    <AttachmentGroup className="w-full max-w-md">
      {files.map(({ name, meta, Icon }) => (
        <Attachment key={name} orientation="vertical">
          <AttachmentMedia>
            <Icon aria-hidden />
          </AttachmentMedia>
          <AttachmentContent>
            <AttachmentTitle>{name}</AttachmentTitle>
            <AttachmentDescription>{meta}</AttachmentDescription>
          </AttachmentContent>
          <AttachmentTrigger aria-label={`Open ${name}`} onClick={() => undefined} />
        </Attachment>
      ))}
    </AttachmentGroup>
  );
}
