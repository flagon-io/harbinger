"use client";

import { ListFilterIcon } from "lucide-react";

import { Button } from "@harbinger/ui/components/ui/button";
import { Checkbox } from "@harbinger/ui/components/ui/checkbox";
import { Label } from "@harbinger/ui/components/ui/label";
import {
  Popover,
  PopoverContent,
  PopoverDescription,
  PopoverHeader,
  PopoverTitle,
  PopoverTrigger,
} from "@harbinger/ui/components/ui/popover";

const statuses = ["Open", "In progress", "Done"];

// A list's filter: a few controls that apply as they change, beside the button that opened them.
export default function PopoverDemo() {
  return (
    <Popover>
      <PopoverTrigger render={<Button variant="outline" />}>
        <ListFilterIcon data-icon="inline-start" />
        Filter
      </PopoverTrigger>
      <PopoverContent align="start">
        <PopoverHeader>
          <PopoverTitle>Status</PopoverTitle>
          <PopoverDescription>Show records that are:</PopoverDescription>
        </PopoverHeader>
        <div className="flex flex-col gap-3">
          {statuses.map((status) => (
            <Label key={status} className="font-normal">
              <Checkbox defaultChecked={status !== "Done"} />
              {status}
            </Label>
          ))}
        </div>
      </PopoverContent>
    </Popover>
  );
}
