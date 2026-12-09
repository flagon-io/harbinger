import { Spinner } from "@harbinger/ui/components/ui/spinner";

export default function SpinnerColors() {
  return (
    <div className="flex items-center gap-4">
      <Spinner />
      <Spinner className="text-muted-foreground" />
      <Spinner className="text-brand" />
      <Spinner className="text-destructive" />
    </div>
  );
}
