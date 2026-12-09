import { Progress, ProgressLabel, ProgressValue } from "@harbinger/ui/components/ui/progress";

export default function ProgressDemo() {
  return (
    <Progress value={64} className="w-full max-w-sm">
      <ProgressLabel>Importing contacts</ProgressLabel>
      <ProgressValue />
    </Progress>
  );
}
