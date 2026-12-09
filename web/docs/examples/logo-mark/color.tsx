import { LogoMark } from "@harbinger/ui/components/logo-mark";

// It's the text's color: in a link it follows the link's, hover included. The link's label says the name, so the mark
// is hidden from screen readers (title="").
export default function LogoMarkColor() {
  return (
    <a href="#top" aria-label="Harbinger" className="text-muted-foreground transition-colors hover:text-foreground">
      <LogoMark size={48} title="" />
    </a>
  );
}
