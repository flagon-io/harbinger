import { LogoMark } from "@harbinger/ui/components/logo-mark";

// Beside the name, which is the link's text: the mark itself is hidden from screen readers.
export default function LogoMarkWithName() {
  return (
    <a href="#" className="flex items-center gap-2.5">
      <LogoMark className="size-8 rounded-lg text-xl" />
      <span className="font-display text-2xl">Harbinger</span>
    </a>
  );
}
