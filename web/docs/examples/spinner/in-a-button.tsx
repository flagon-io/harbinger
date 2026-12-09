import { Button } from "@harbinger/ui/components/ui/button";
import { Spinner } from "@harbinger/ui/components/ui/spinner";

// In a button, the label says what's happening, so the spinner is hidden from screen readers.
export default function SpinnerInAButton() {
  return (
    <div className="flex flex-wrap items-center gap-2">
      <Button disabled>
        <Spinner aria-hidden data-icon="inline-start" />
        Saving…
      </Button>
      <Button variant="outline" disabled>
        <Spinner aria-hidden data-icon="inline-start" />
        Sending invitation…
      </Button>
    </div>
  );
}
