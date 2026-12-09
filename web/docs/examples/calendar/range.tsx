"use client";

import { useState } from "react";

import { Calendar } from "@harbinger/ui/components/ui/calendar";

type Range = { from: Date | undefined; to?: Date };

// A range over two months: from the first day chosen to the second.
export default function CalendarRange() {
  const [range, setRange] = useState<Range | undefined>({ from: new Date(2026, 11, 14), to: new Date(2026, 11, 18) });
  return (
    <Calendar
      mode="range"
      selected={range}
      onSelect={setRange}
      numberOfMonths={2}
      defaultMonth={new Date(2026, 11, 1)}
      className="rounded-lg border"
    />
  );
}
