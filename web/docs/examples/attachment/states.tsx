import { CircleAlertIcon, FileTextIcon, UploadIcon } from "lucide-react";

import {
  Attachment,
  AttachmentContent,
  AttachmentDescription,
  AttachmentMedia,
  AttachmentTitle,
} from "@harbinger/ui/components/ui/attachment";
import { Spinner } from "@harbinger/ui/components/ui/spinner";

// Its state paints it: a dashed edge before anything's chosen, a shimmer while it uploads, the destructive color on
// failure. The description says the same in words.
export default function AttachmentStates() {
  return (
    <div className="flex flex-col gap-3">
      <Attachment state="idle">
        <AttachmentMedia>
          <UploadIcon aria-hidden />
        </AttachmentMedia>
        <AttachmentContent>
          <AttachmentTitle>Add a file</AttachmentTitle>
          <AttachmentDescription>Up to 25 MB</AttachmentDescription>
        </AttachmentContent>
      </Attachment>
      <Attachment state="uploading">
        <AttachmentMedia>
          <Spinner />
        </AttachmentMedia>
        <AttachmentContent>
          <AttachmentTitle>Price list.xlsx</AttachmentTitle>
          <AttachmentDescription>Uploading, 64%</AttachmentDescription>
        </AttachmentContent>
      </Attachment>
      <Attachment state="error">
        <AttachmentMedia>
          <CircleAlertIcon aria-hidden />
        </AttachmentMedia>
        <AttachmentContent>
          <AttachmentTitle>Floor plan.png</AttachmentTitle>
          <AttachmentDescription>Too large: the limit is 25 MB</AttachmentDescription>
        </AttachmentContent>
      </Attachment>
      <Attachment state="done">
        <AttachmentMedia>
          <FileTextIcon aria-hidden />
        </AttachmentMedia>
        <AttachmentContent>
          <AttachmentTitle>Agreement.pdf</AttachmentTitle>
          <AttachmentDescription>PDF · 284 KB</AttachmentDescription>
        </AttachmentContent>
      </Attachment>
    </div>
  );
}
