import { PageHeader } from "@harbinger/ui/components/page-header";
import { Button } from "@harbinger/ui/components/ui/button";

// The top of a signed-in page: its title, a line on what it's for, and its own action at the right.
export default function PageHeaderDemo() {
  return (
    <div className="w-full">
      <PageHeader title="Contacts" actions={<Button>New contact</Button>}>
        Everyone your workspace works with.
      </PageHeader>
    </div>
  );
}
