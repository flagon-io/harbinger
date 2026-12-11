"use client";

import dynamic from "next/dynamic";
import type { ComponentProps } from "react";

import type { ReportChart } from "./report-chart";

const Chart = dynamic(() => import("./report-chart").then((m) => m.ReportChart), { ssr: false });

// The chart, loaded once the page is in rather than with it: the charting library is the heaviest thing these pages
// would ship, and the number or the table beside every chart already says what it shows, so nothing waits on it. Its
// place is held at its height, so nothing moves when it arrives.
export function LazyReportChart(props: ComponentProps<typeof ReportChart>) {
  return (
    <div className={props.compact ? "h-20 w-full" : "h-64 w-full"}>
      <Chart {...props} />
    </div>
  );
}
