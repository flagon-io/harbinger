import { TriangleAlertIcon } from "lucide-react";

import { LocalTime } from "@harbinger/ui/components/local-time";

import { expiryOf } from "@/lib/tokens";

// The line a token's expiry needs, if it needs one: none set, passed, or within a week; nothing otherwise. Reckoned
// on the server, at the request's moment, so it's the same however the page is drawn.
export function ExpiryWarning({ expiresAt, now }: { expiresAt: string | null; now: number }) {
  const expiry = expiryOf(expiresAt, now);
  if (expiry.state === "later") {
    return null;
  }
  const expired = expiry.state === "expired";
  return (
    <p className={`flex items-center gap-1.5 text-sm ${expired ? "text-destructive" : "text-foreground"}`}>
      <TriangleAlertIcon aria-hidden className="size-4 shrink-0" />
      {expiry.state === "never" && "This token has no expiration date."}
      {expiry.state === "soon" && `This token expires in ${expiry.days === 1 ? "a day" : `${expiry.days} days`}.`}
      {expired && expiresAt && (
        <span>
          This token expired on <LocalTime value={expiresAt} />.
        </span>
      )}
    </p>
  );
}
