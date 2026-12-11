import type { ReactNode } from "react";

// A page's heading, the one h1, and a line on what it's for, with anything that belongs beside it (a badge for its
// state) after the title.
export function PageHeader({
  title,
  description,
  badges,
}: {
  title: ReactNode;
  description?: ReactNode;
  badges?: ReactNode;
}) {
  return (
    <div className="flex flex-col gap-2">
      <div className="flex flex-wrap items-center gap-2">
        <h1 className="font-semibold tracking-tight text-2xl wrap-break-word">{title}</h1>
        {badges}
      </div>
      {description && <p className="text-sm text-pretty text-muted-foreground">{description}</p>}
    </div>
  );
}
