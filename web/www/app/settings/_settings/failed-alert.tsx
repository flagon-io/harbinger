import { Alert, AlertDescription, AlertTitle } from "@harbinger/ui/components/ui/alert";

// What went wrong with a change, over its form or in its dialog: what wasn't done, why, and the API's request ID to
// quote to support. Nothing when there's nothing to say: a field's own error is shown on the field.
export function FailedAlert({ title, message, requestId }: { title: string; message?: string; requestId?: string }) {
  if (!message) {
    return null;
  }
  return (
    <Alert variant="destructive">
      <AlertTitle>{title}</AlertTitle>
      <AlertDescription>
        <p>{message}</p>
        {requestId && (
          <p className="text-xs">
            Request ID: <code className="font-mono">{requestId}</code>
          </p>
        )}
      </AlertDescription>
    </Alert>
  );
}
