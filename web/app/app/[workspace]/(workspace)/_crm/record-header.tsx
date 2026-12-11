import type { ReactNode } from "react";

// The top of a record's page (a contact, a customer, a deal): its name, a line on what it is, and what can be done to
// it, at the right on a wide screen and under the line on a phone, over the same rule a settings page's header has
// (SettingsHeader), so a record's page reads as one of the workspace's.
export function RecordHeader({
  title,
  badges,
  children,
  tags,
  actions,
}: {
  title: ReactNode;
  /** beside the title: what kind of record, or where it stands */
  badges?: ReactNode;
  children?: ReactNode;
  /** under the line: the record's tags, in the foreground, so they're seen at a glance */
  tags?: ReactNode;
  actions?: ReactNode;
}) {
  return (
    <header className="mb-8 flex flex-col gap-4 border-b pb-6 sm:flex-row sm:items-start sm:justify-between">
      <div className="flex min-w-0 flex-col gap-2">
        <div className="flex flex-wrap items-center gap-x-3 gap-y-2">
          <h1 className="min-w-0 type-heading text-3xl wrap-break-word">{title}</h1>
          {badges}
        </div>
        {children && <div className="text-pretty text-muted-foreground">{children}</div>}
        {tags && <div className="pt-1">{tags}</div>}
      </div>
      {actions && <div className="flex shrink-0 flex-wrap gap-2">{actions}</div>}
    </header>
  );
}
