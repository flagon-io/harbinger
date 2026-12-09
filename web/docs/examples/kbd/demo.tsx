import { Kbd, KbdGroup } from "@harbinger/ui/components/ui/kbd";

export default function KbdDemo() {
  return (
    <p className="text-muted-foreground">
      Search with{" "}
      <KbdGroup>
        <Kbd>Ctrl</Kbd>
        <Kbd>K</Kbd>
      </KbdGroup>
    </p>
  );
}
