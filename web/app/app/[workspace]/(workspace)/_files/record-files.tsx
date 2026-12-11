import { FileIcon, ImageIcon } from "lucide-react";

import { LocalTime } from "@harbinger/ui/components/local-time";
import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { Badge } from "@harbinger/ui/components/ui/badge";
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from "@harbinger/ui/components/ui/empty";

import { ListRow, SettingsList } from "@harbinger/ui/components/list-row";
import { LoadError } from "@/app/(account)/settings/_settings/load-error";
import { api } from "@/lib/api";
import {
  RECORD_FILES_LIMIT,
  type RecordFile,
  attachmentsPath,
  fileState,
  formatBytes,
  isImage,
  shownVersion,
} from "@/lib/files";

import { AttachFiles, type FilesRecord, OpenFile, RemoveFile } from "./attach-files";

/** The section's words, for a record's page and its loading state alike. */
export const filesSection = {
  id: "record-files",
  title: "Files",
  description: "Photos and documents kept with it. Take a photo on a phone, or attach any file up to 64 MB.",
};

// A record's files, on any record's page (GET .../objects/{object}/records/{recordId}/attachments): newest first, each
// with where it stands, its type, size and when it was attached, Open and Remove (never on a file kept as a record, a
// signed quote, which stays as it was made); Take a photo and Attach files above them. The API decides who may; an
// install that keeps no files says so.
export async function RecordFiles({ record, name }: { record: FilesRecord; name: string }) {
  const res = await api<RecordFile[]>(
    "GET",
    `${attachmentsPath(record.workspaceId, record.object, record.recordId)}?limit=${RECORD_FILES_LIMIT}`,
  );
  if (!res.ok) {
    return (
      <SettingsSection {...filesSection}>
        <LoadError
          title={res.status === 503 ? "Files aren't available right now" : "Its files can't be loaded just now"}
          requestId={res.requestId}
        />
      </SettingsSection>
    );
  }
  return (
    <SettingsSection {...filesSection} action={<AttachFiles record={record} />}>
      {res.data.length === 0 ? (
        <Empty className="border">
          <EmptyHeader>
            <EmptyTitle>No files yet</EmptyTitle>
            <EmptyDescription>Photos from the work, documents and anything else kept with {name}.</EmptyDescription>
          </EmptyHeader>
        </Empty>
      ) : (
        <SettingsList label="Files">
          {res.data.map((f) => {
            const titleId = `file-${f.id}-title`;
            const state = fileState(f);
            const v = shownVersion(f);
            const attached = f.attachments.find((a) => a.object === record.object && a.id === record.recordId);
            return (
              <ListRow
                key={f.id}
                icon={v && isImage(v.content_type) ? <ImageIcon /> : <FileIcon />}
                title={
                  <>
                    <span id={titleId} className="min-w-0 wrap-break-word">
                      {f.name}
                    </span>
                    {!state.ready && <Badge variant={state.failed ? "destructive" : "secondary"}>{state.label}</Badge>}
                  </>
                }
                description={
                  <span className="block wrap-break-word">
                    {v ? `${formatBytes(v.size)} · ` : ""}
                    Attached <LocalTime value={attached?.attached_at ?? f.created_at} />
                  </span>
                }
                actions={
                  <>
                    {state.ready && (
                      <OpenFile record={record} fileId={f.id} id={`file-${f.id}-open`} titleId={titleId} />
                    )}
                    {!f.write_once && (
                      <RemoveFile
                        record={record}
                        fileId={f.id}
                        name={f.name}
                        id={`file-${f.id}-remove`}
                        titleId={titleId}
                        sectionId={filesSection.id}
                      />
                    )}
                  </>
                }
              />
            );
          })}
        </SettingsList>
      )}
    </SettingsSection>
  );
}
