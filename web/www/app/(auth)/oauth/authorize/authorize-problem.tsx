import { CircleAlertIcon } from "lucide-react";

import { Alert, AlertDescription, AlertTitle } from "@harbinger/ui/components/ui/alert";

import { AuthFrame } from "../../_auth/auth-frame";

// An authorization request that can't go ahead, and mustn't go back to the app: its parameters can't be read, or its
// client or redirect URI didn't check out. Said plainly, on this page, with no way onward but to close it: sending
// the browser to an address that didn't check out is what an attacker would want.
export function AuthorizeProblem({ title, problem }: { title: string; problem: string }) {
  return (
    <AuthFrame width="wide" title={title} subtitle="Nothing has been shared, and you haven't been sent anywhere.">
      <div className="flex flex-col gap-4">
        <Alert variant="destructive">
          <CircleAlertIcon aria-hidden />
          <AlertTitle>The app&apos;s request isn&apos;t one we can accept</AlertTitle>
          <AlertDescription>{problem}</AlertDescription>
        </Alert>
        <p className="text-sm text-muted-foreground">
          You can close this page. If you keep seeing this, the app that sent you here may be misconfigured, or may not
          be what it says it is.
        </p>
      </div>
    </AuthFrame>
  );
}
