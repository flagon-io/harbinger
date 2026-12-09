import { Wordmark } from "@harbinger/ui/components/wordmark";

// Sized like text and set on the text's baseline, so a label beside it lines up, whatever its face or size.
export default function WordmarkBaseline() {
  return (
    <a href="#top" className="flex items-baseline gap-2">
      <Wordmark className="text-3xl" />
      <span className="text-lg text-muted-foreground">Docs</span>
    </a>
  );
}
