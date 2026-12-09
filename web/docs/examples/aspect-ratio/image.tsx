import { AspectRatio } from "@harbinger/ui/components/ui/aspect-ratio";

// An uploaded image, cropped to the box rather than stretched, with what it shows in its alt text.
export default function AspectRatioImage() {
  return (
    <div className="w-full max-w-xs">
      <AspectRatio ratio={4 / 3} className="overflow-hidden rounded-lg border">
        <svg viewBox="0 0 400 300" role="img" aria-label="A placeholder: a sun over two hills" className="size-full">
          <rect width="400" height="300" className="fill-muted" />
          <circle cx="300" cy="90" r="40" className="fill-brand" />
          <path d="M0 300 L0 200 Q100 120 200 200 T400 180 L400 300 Z" className="fill-foreground/20" />
        </svg>
      </AspectRatio>
    </div>
  );
}
