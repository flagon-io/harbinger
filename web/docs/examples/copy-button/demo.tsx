import { CopyButton } from "@harbinger/ui/components/copy-button";

export default function CopyButtonDemo() {
  return (
    <div className="flex w-full max-w-md items-center gap-2">
      <code className="min-w-0 flex-1 truncate rounded-md bg-muted px-3 py-2 font-mono">
        workspace_01jejw4zryfh5stagv7h6nwvvg
      </code>
      <CopyButton value="workspace_01jejw4zryfh5stagv7h6nwvvg" label="Copy the workspace ID" />
    </div>
  );
}
