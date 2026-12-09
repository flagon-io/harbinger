"use client";

import { Calendar } from "@harbinger/ui/components/ui/calendar";

// Days that can't be chosen: weekends, and everything before today.
export default function CalendarDisabledDays() {
  return (
    <Calendar
      mode="single"
      defaultMonth={new Date(2026, 11, 1)}
      disabled={[{ before: new Date(2026, 11, 8) }, { dayOfWeek: [0, 6] }]}
      className="rounded-lg border"
    />
  );
}
