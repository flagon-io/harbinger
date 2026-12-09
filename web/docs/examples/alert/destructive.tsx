import { CircleAlertIcon } from "lucide-react";

import { Alert, AlertDescription, AlertTitle } from "@harbinger/ui/components/ui/alert";

export default function AlertDestructive() {
  return (
    <Alert variant="destructive">
      <CircleAlertIcon />
      <AlertTitle>The import stopped</AlertTitle>
      <AlertDescription>Row 42 has no name. Fix it and upload the file again.</AlertDescription>
    </Alert>
  );
}
