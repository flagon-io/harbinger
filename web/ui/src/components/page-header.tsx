import type { ReactNode } from "react";

/**
 * The top of a page, the same everywhere a signed-in page has one (the app, its settings, the operators' console): its
 * title, a line on what it's for, and the page's own actions at the right, over a rule. The page gives the rest.
 */
export function PageHeader({
  title,
  children,
  actions,
}: {
  title: ReactNode;
  /** a line on what the page is for, or what the record is */
  children?: ReactNode;
  actions?: ReactNode;
}) {
  return (
    <header className="mb-8 flex flex-col gap-4 border-b pb-6 sm:flex-row sm:items-end sm:justify-between">
      <div className="flex min-w-0 flex-col gap-1.5">
        <h1 className="text-2xl font-semibold tracking-tight wrap-break-word">{title}</h1>
        {children && <div className="text-sm text-pretty text-muted-foreground">{children}</div>}
      </div>
      {actions && <div className="flex shrink-0 flex-wrap gap-2">{actions}</div>}
    </header>
  );
}
