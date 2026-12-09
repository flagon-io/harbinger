import { InfoIcon } from "lucide-react";

import { Alert, AlertDescription, AlertTitle } from "@harbinger/ui/components/ui/alert";

export default function AlertDemo() {
  return (
    <Alert className="max-w-lg">
      <InfoIcon />
      <AlertTitle>Exports run overnight</AlertTitle>
      <AlertDescription>
        A large export is emailed to you once it&apos;s ready, usually within an hour.
      </AlertDescription>
    </Alert>
  );
}
