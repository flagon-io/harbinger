import { ErrorState } from "@harbinger/ui/components/error-state";

// Without a retry or a reference: only what happened, and the way home.
export default function ErrorStateMinimal() {
  return <ErrorState home="/design-system/components/error-state" />;
}
