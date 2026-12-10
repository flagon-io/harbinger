import { TriangleAlertIcon } from "lucide-react";

import { LocalTime } from "@harbinger/ui/components/local-time";
import { Alert, AlertDescription, AlertTitle } from "@harbinger/ui/components/ui/alert";

import { expiryOf } from "@/lib/tokens";

// The line a token's expiry needs, if it needs one: none set (in the warning's color), passed, or within a week;
// nothing otherwise. Reckoned on the server, at the request's moment, so it's the same however the page is drawn.
export function ExpiryWarning({ expiresAt, now }: { expiresAt: string | null; now: number }) {
  const expiry = expiryOf(expiresAt, now);
  if (expiry.state === "later") {
    return null;
  }
  if (expiry.state === "never") {
    return <NeverExpires />;
  }
  const expired = expiry.state === "expired";
  return (
    <p className={`flex items-center gap-1.5 text-sm ${expired ? "text-destructive" : "text-foreground"}`}>
      <TriangleAlertIcon aria-hidden className="size-4 shrink-0" />
      {expiry.state === "soon" && `This token expires in ${expiry.days === 1 ? "a day" : `${expiry.days} days`}.`}
      {expired && expiresAt && (
        <span>
          This token expired on <LocalTime value={expiresAt} />.
        </span>
      )}
    </p>
  );
}

// A token with no expiration, marked as the risk it is: in its row, and as its page's "Expires".
export function NeverExpires() {
  return (
    <span className="flex items-center gap-1.5 text-sm text-warning">
      <TriangleAlertIcon aria-hidden className="size-4 shrink-0" />
      Never expires
    </span>
  );
}

// What a new token's form says when "No expiration" is chosen: the risk, and what to do instead.
export function NeverExpiresAlert() {
  return (
    <Alert>
      <TriangleAlertIcon aria-hidden className="text-warning" />
      <AlertTitle>This token will never expire</AlertTitle>
      <AlertDescription>
        Tokens that never expire are a risk: anyone who gets hold of one can use it until someone revokes it. Set an
        expiration date.
      </AlertDescription>
    </Alert>
  );
}
