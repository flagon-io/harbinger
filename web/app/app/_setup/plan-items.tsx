import type { PlanItem } from "@/lib/setup-plan";

/**
 * What a setup plan adds, for the person to confirm it knowing: each bundle with who it's for and every app it brings,
 * each app with what it does. The assistant's proposal and the form's choice show the same, so either path says what
 * confirming means before anything is saved.
 */
export function PlanItems({ items, className }: { items: PlanItem[]; className?: string }) {
  return (
    <ul className={["flex flex-col gap-3", className].filter(Boolean).join(" ")}>
      {items.map((item) => (
        <li key={item.slug} className="flex flex-col gap-1">
          <span className="font-medium">{item.name}</span>
          <span className="text-muted-foreground">{item.summary}</span>
          {item.apps.length > 0 && <AppList apps={item.apps} label={`What the ${item.name} adds`} />}
        </li>
      ))}
    </ul>
  );
}

/** A bundle's apps, each with what it does. */
export function AppList({ apps, label }: { apps: PlanItem["apps"]; label: string }) {
  return (
    <ul aria-label={label} className="flex flex-col gap-1 border-s ps-3">
      {apps.map((a) => (
        <li key={a.name}>
          <span className="font-medium">{a.name}</span>
          <span className="text-muted-foreground">: {a.summary}</span>
        </li>
      ))}
    </ul>
  );
}
