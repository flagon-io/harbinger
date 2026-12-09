import { CheckCircle2Icon } from "lucide-react";

import { Alert, AlertTitle } from "@harbinger/ui/components/ui/alert";

export default function AlertTitleOnly() {
  return (
    <Alert className="max-w-lg">
      <CheckCircle2Icon />
      <AlertTitle>Your email address is verified.</AlertTitle>
    </Alert>
  );
}
