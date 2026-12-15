"use client";

import type { ComponentProps } from "react";

import { type ObjectRecord, recordName } from "@/lib/objects";

import { ObjectList } from "../../_views/object-list";
import { DeleteRecord } from "./row-actions";

// A workspace's own object's records, in the list with views, filters, sort, columns and layouts, each row with its
// delete action, as the plain table had.
export function CustomObjectList(props: Omit<ComponentProps<typeof ObjectList>, "rowActions">) {
  return (
    <ObjectList
      {...props}
      rowActions={(record) => (
        <DeleteRecord
          workspaceId={props.workspaceId}
          objectKey={props.object.key}
          record={{ id: record.id, name: recordName(props.object, record as unknown as ObjectRecord) }}
        />
      )}
    />
  );
}
