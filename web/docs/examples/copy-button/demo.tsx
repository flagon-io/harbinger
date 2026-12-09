import { CopyButton } from "@harbinger/ui/components/copy-button";

export default function CopyButtonDemo() {
  return (
    <div className="flex w-full max-w-md items-center gap-2">
      <code className="min-w-0 flex-1 truncate rounded-md bg-muted px-3 py-2 font-mono">
        0193a5c2-7f1e-7c4b-9d2a-1b3c4d5e6f70
      </code>
      <CopyButton value="0193a5c2-7f1e-7c4b-9d2a-1b3c4d5e6f70" label="Copy the workspace ID" />
    </div>
  );
}
