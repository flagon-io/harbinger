import { Progress } from "@harbinger/ui/components/ui/progress";

export default function ProgressValues() {
  return (
    <div className="flex w-full max-w-sm flex-col gap-4">
      {[0, 25, 60, 100].map((value) => (
        <Progress key={value} value={value} aria-label={`${value}% done`} />
      ))}
    </div>
  );
}
