import { TriangleAlertIcon } from "lucide-react";
import type { ReactNode } from "react";

/**
 * A part of a settings page: a heading, a line on what it's for, an action at the heading's right when there is one,
 * then its content on the page itself, never in a filled card. In it goes a bordered list (rows of shadcn's Item), a
 * FactList, or a form with its submit at the bottom right over a rule. The heading takes focus when what it held is
 * gone (the row whose button was pressed, revoked), so focus is never lost to the top of the page.
 */
export function SettingsSection({
  id,
  title,
  description,
  action,
  destructive = false,
  children,
}: {
  /** the heading's id, which names the section */
  id: string;
  title: ReactNode;
  description?: ReactNode;
  action?: ReactNode;
  /** for what can't be undone: the heading in the destructive color, after a warning icon, as danger always is */
  destructive?: boolean;
  children: ReactNode;
}) {
  return (
    <section aria-labelledby={id} className="flex flex-col gap-4">
      <div className="flex flex-col gap-3 sm:flex-row sm:items-end sm:justify-between">
        <div className="flex min-w-0 flex-col gap-1">
          <h2
            id={id}
            tabIndex={-1}
            className={
              destructive
                ? "text-destructive font-semibold tracking-tight flex items-center gap-1.5 text-base outline-none"
                : "font-semibold tracking-tight text-base outline-none"
            }
          >
            {destructive && <TriangleAlertIcon aria-hidden className="size-4 shrink-0" />}
            {title}
          </h2>
          {description && <p className="text-muted-foreground text-sm text-pretty">{description}</p>}
        </div>
        {action && <div className="flex shrink-0 gap-2">{action}</div>}
      </div>
      {children}
    </section>
  );
}

/** Facts about one thing, a term and its value a row, in a bordered list: a session's, a token's. */
export function FactList({ facts }: { facts: readonly (readonly [term: string, value: ReactNode])[] }) {
  return (
    <dl className="flex flex-col rounded-lg border">
      {facts.map(([term, value]) => (
        <div key={term} className="flex flex-col gap-1 border-b px-4 py-3 last:border-b-0 sm:flex-row sm:gap-4">
          <dt className="text-muted-foreground text-sm sm:w-48 sm:shrink-0">{term}</dt>
          <dd className="min-w-0 text-sm wrap-break-word">{value}</dd>
        </div>
      ))}
    </dl>
  );
}
