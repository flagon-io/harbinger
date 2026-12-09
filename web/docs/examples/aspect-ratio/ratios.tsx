import { AspectRatio } from "@harbinger/ui/components/ui/aspect-ratio";

export default function AspectRatioRatios() {
  return (
    <div className="grid w-full grid-cols-3 items-start gap-4">
      {[
        ["1:1", 1],
        ["4:3", 4 / 3],
        ["16:9", 16 / 9],
      ].map(([label, ratio]) => (
        <AspectRatio
          key={label}
          ratio={Number(ratio)}
          className="flex items-center justify-center rounded-lg bg-muted text-muted-foreground"
        >
          {label}
        </AspectRatio>
      ))}
    </div>
  );
}
