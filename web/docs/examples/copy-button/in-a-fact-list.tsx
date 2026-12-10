import { CopyButton } from "@harbinger/ui/components/copy-button";
import { FactList } from "@harbinger/ui/components/settings-section";

// Beside a value someone will paste elsewhere: an ID, an address. Each button says what it copies.
export default function CopyButtonInAFactList() {
  return (
    <div className="w-full">
      <FactList
        facts={[
          ["Workspace", "Acme Supply"],
          [
            "Workspace ID",
            <span key="id" className="flex min-w-0 items-center gap-2">
              <code className="min-w-0 font-mono break-all">workspace_01jejw4zryfh5stagv7h6nwvvg</code>
              <CopyButton
                value="workspace_01jejw4zryfh5stagv7h6nwvvg"
                label="Copy the workspace ID"
                variant="ghost"
                size="icon-xs"
              />
            </span>,
          ],
          [
            "Inbound address",
            <span key="address" className="flex items-center gap-2">
              <code className="font-mono">acme@in.example.com</code>
              <CopyButton value="acme@in.example.com" label="Copy the inbound address" variant="ghost" size="icon-xs" />
            </span>,
          ],
        ]}
      />
    </div>
  );
}
