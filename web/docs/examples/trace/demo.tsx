import { CheckIcon, SearchIcon } from "lucide-react";

import {
  Trace,
  TraceCollapsible,
  TraceCollapsibleContent,
  TraceCollapsibleTrigger,
  TraceDescription,
  TraceIcon,
  TraceLine,
  TraceTitle,
} from "@harbinger/ui/components/ui/trace";

// What an assistant did to answer, a line a step: done, running, waiting, each with its time. A step with detail opens.
export default function TraceDemo() {
  return (
    <Trace className="max-w-md">
      <TraceCollapsible>
        <TraceCollapsibleTrigger>
          <TraceLine>
            <TraceIcon>
              <SearchIcon />
            </TraceIcon>
            <TraceTitle>Searched Acme Supply&apos;s records</TraceTitle>
            <TraceDescription>1.2s</TraceDescription>
          </TraceLine>
        </TraceCollapsibleTrigger>
        <TraceCollapsibleContent>Found 37 open tasks across 4 projects.</TraceCollapsibleContent>
      </TraceCollapsible>
      <div>
        <TraceLine>
          <TraceIcon>
            <CheckIcon />
          </TraceIcon>
          <TraceTitle>Read the 5 due today</TraceTitle>
          <TraceDescription>0.4s</TraceDescription>
        </TraceLine>
      </div>
      <div>
        <TraceLine status="running">
          <TraceTitle>Writing the summary</TraceTitle>
        </TraceLine>
      </div>
    </Trace>
  );
}
