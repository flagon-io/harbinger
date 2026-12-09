import type { PageHistory } from "@/lib/page-history";

const day = new Intl.DateTimeFormat("en-US", { dateStyle: "medium", timeZone: "UTC" });

// Who wrote the page, and when and by whom it last changed, from git: names only.
export function PageCredits({ history }: { history: PageHistory | undefined }) {
  if (!history) return null;
  const { created, updated } = history;
  const same = created.author === updated.author;
  return (
    <p className="text-sm/8 text-muted-foreground">
      Written by <span className="font-medium text-foreground">{created.author}</span>
      {" · "}Updated <time dateTime={updated.date}>{day.format(new Date(updated.date))}</time>
      {!same && (
        <>
          {" "}
          by <span className="font-medium text-foreground">{updated.author}</span>
        </>
      )}
    </p>
  );
}
