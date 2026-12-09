import { CircleAlertIcon, CircleCheckIcon, CircleDashedIcon, LoaderIcon } from "lucide-react";

import { Trace, TraceIcon, TraceLine, TraceTitle } from "@harbinger/ui/components/ui/trace";

// The status says itself in the title too: the color and shimmer are only a second signal.
export default function TraceStatuses() {
  return (
    <Trace className="max-w-md">
      <div>
        <TraceLine>
          <TraceIcon>
            <CircleCheckIcon />
          </TraceIcon>
          <TraceTitle>Done: listed members</TraceTitle>
        </TraceLine>
      </div>
      <div>
        <TraceLine status="running">
          <TraceIcon>
            <LoaderIcon className="animate-spin motion-reduce:animate-none" />
          </TraceIcon>
          <TraceTitle>Running: reading records</TraceTitle>
        </TraceLine>
      </div>
      <div>
        <TraceLine status="pending">
          <TraceIcon>
            <CircleDashedIcon />
          </TraceIcon>
          <TraceTitle>Waiting: drafting the reply</TraceTitle>
        </TraceLine>
      </div>
      <div>
        <TraceLine status="error">
          <TraceIcon>
            <CircleAlertIcon />
          </TraceIcon>
          <TraceTitle>Failed: the files couldn&apos;t be read</TraceTitle>
        </TraceLine>
      </div>
    </Trace>
  );
}
