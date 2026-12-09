import { Spinner } from "@harbinger/ui/components/ui/spinner";

export default function SpinnerDemo() {
  return (
    <div className="flex items-center gap-2 text-muted-foreground">
      <Spinner />
      Loading records…
    </div>
  );
}
