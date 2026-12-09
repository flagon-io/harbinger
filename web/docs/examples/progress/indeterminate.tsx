import { Progress, ProgressLabel } from "@harbinger/ui/components/ui/progress";

// value={null}: it's running, and how far along isn't known.
export default function ProgressIndeterminate() {
  return (
    <Progress value={null} className="w-full max-w-sm">
      <ProgressLabel>Preparing the export</ProgressLabel>
    </Progress>
  );
}
