import { Wordmark } from "@harbinger/ui/components/wordmark";

// At display sizes only: the mark as the name's H. The link is called "Harbinger", and copies as the word.
export default function WordmarkLead() {
  return (
    <a href="#top" className="flex">
      <Wordmark lead markColor="var(--mark)" className="text-5xl sm:text-7xl" />
    </a>
  );
}
