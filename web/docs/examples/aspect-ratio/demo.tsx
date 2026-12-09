import { AspectRatio } from "@harbinger/ui/components/ui/aspect-ratio";

// A 16:9 box that keeps its shape at any width: for an image, a video or a chart.
export default function AspectRatioDemo() {
  return (
    <div className="w-full max-w-sm">
      <AspectRatio
        ratio={16 / 9}
        className="flex items-center justify-center rounded-lg bg-muted text-muted-foreground"
      >
        16:9
      </AspectRatio>
    </div>
  );
}
