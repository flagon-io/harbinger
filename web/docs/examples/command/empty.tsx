import { Command, CommandEmpty, CommandInput, CommandList } from "@harbinger/ui/components/ui/command";

// What shows when nothing matches: say so, and what to try.
export default function CommandEmptyExample() {
  return (
    <Command className="max-w-sm rounded-lg border">
      <CommandInput placeholder="Search members…" defaultValue="zzz" />
      <CommandList>
        <CommandEmpty>No member matches “zzz”. Check the spelling, or invite them.</CommandEmpty>
      </CommandList>
    </Command>
  );
}
