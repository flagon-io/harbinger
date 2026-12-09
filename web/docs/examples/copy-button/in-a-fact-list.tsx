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
            <span key="id" className="flex items-center gap-2">
              <code className="font-mono">0193a5c2-7f1e-7c4b</code>
              <CopyButton value="0193a5c2-7f1e-7c4b" label="Copy the workspace ID" variant="ghost" size="icon-xs" />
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
