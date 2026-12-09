import { InfoIcon } from "lucide-react";

import { Alert, AlertDescription, AlertTitle } from "@harbinger/ui/components/ui/alert";

export default function AlertDefault() {
  return (
    <Alert>
      <InfoIcon />
      <AlertTitle>Two-step sign-in is on</AlertTitle>
      <AlertDescription>You&apos;ll be asked for a code when you sign in on a new device.</AlertDescription>
    </Alert>
  );
}
