"use client";

import { ChevronRightIcon } from "lucide-react";

import { FormField } from "@harbinger/ui/components/form-field";
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from "@harbinger/ui/components/ui/collapsible";
import { Input } from "@harbinger/ui/components/ui/input";

// Settings few people need, folded away under the ones everyone does.
export default function CollapsibleAdvanced() {
  return (
    <div className="flex w-full max-w-sm flex-col gap-4">
      <FormField label="Workspace name">{(control) => <Input {...control} defaultValue="Acme Supply" />}</FormField>
      <Collapsible className="flex flex-col gap-4">
        <CollapsibleTrigger className="group flex items-center gap-1 self-start text-sm font-medium">
          <ChevronRightIcon className="size-4 transition-transform group-data-panel-open:rotate-90" />
          Advanced
        </CollapsibleTrigger>
        <CollapsibleContent>
          <FormField label="Address" description="Used in the workspace's links.">
            {(control) => <Input {...control} defaultValue="acme-supply" />}
          </FormField>
        </CollapsibleContent>
      </Collapsible>
    </div>
  );
}
