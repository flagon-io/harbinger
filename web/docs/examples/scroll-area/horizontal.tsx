import { ScrollArea, ScrollBar } from "@harbinger/ui/components/ui/scroll-area";

const files = ["Brief.pdf", "Plan.xlsx", "Logo.svg", "Notes.md", "Photo.jpg", "Contract.pdf", "Budget.csv"];

// Sideways: a row of cards, with a horizontal scrollbar added beside the vertical one.
export default function ScrollAreaHorizontal() {
  return (
    <ScrollArea className="w-full max-w-md rounded-md border">
      <div className="flex w-max gap-3 p-4">
        {files.map((file) => (
          <div key={file} className="flex h-24 w-32 items-end rounded-md bg-muted p-2 font-medium">
            {file}
          </div>
        ))}
      </div>
      <ScrollBar orientation="horizontal" />
    </ScrollArea>
  );
}
