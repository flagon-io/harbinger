import {
  ContextMenu,
  ContextMenuContent,
  ContextMenuItem,
  ContextMenuSeparator,
  ContextMenuShortcut,
  ContextMenuTrigger,
} from "@harbinger/ui/components/ui/context-menu";

// A shortcut to actions that are also on the page: right-click (or long-press) the card.
export default function ContextMenuDemo() {
  return (
    <ContextMenu>
      <ContextMenuTrigger className="flex h-36 w-full max-w-sm flex-col items-center justify-center gap-1 rounded-lg border border-dashed text-center">
        <span className="font-medium">Spring planning</span>
        <span className="text-muted-foreground">Right-click for its actions</span>
      </ContextMenuTrigger>
      <ContextMenuContent className="w-52">
        <ContextMenuItem>
          Open
          <ContextMenuShortcut>Enter</ContextMenuShortcut>
        </ContextMenuItem>
        <ContextMenuItem>
          Rename
          <ContextMenuShortcut>F2</ContextMenuShortcut>
        </ContextMenuItem>
        <ContextMenuItem>Duplicate</ContextMenuItem>
        <ContextMenuSeparator />
        <ContextMenuItem variant="destructive">Archive</ContextMenuItem>
      </ContextMenuContent>
    </ContextMenu>
  );
}
