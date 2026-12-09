import { MailIcon } from "lucide-react";

import { Alert, AlertAction, AlertDescription, AlertTitle } from "@harbinger/ui/components/ui/alert";
import { Button } from "@harbinger/ui/components/ui/button";

// Something to do about it, at the alert's top right.
export default function AlertWithAction() {
  return (
    <Alert className="max-w-lg">
      <MailIcon />
      <AlertTitle>Verify your email address</AlertTitle>
      <AlertDescription>We sent a link to sam@acme.example. It expires in a day.</AlertDescription>
      <AlertAction>
        <Button size="xs" variant="outline">
          Resend
        </Button>
      </AlertAction>
    </Alert>
  );
}
