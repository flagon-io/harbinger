import { Wordmark } from "@harbinger/ui/components/wordmark";

// Sized like text and set on the text's baseline, so a name beside it lines up, as in the docs' header.
export default function WordmarkBaseline() {
  return (
    <a href="#" className="flex items-baseline gap-2">
      <Wordmark className="text-3xl" />
      <span className="text-lg text-muted-foreground">Docs</span>
    </a>
  );
}
