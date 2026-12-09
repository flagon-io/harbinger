"use client";

import { Calendar } from "@harbinger/ui/components/ui/calendar";

// Month and year as menus, for a date far from today: a contact's start date.
export default function CalendarDropdowns() {
  return (
    <Calendar
      mode="single"
      captionLayout="dropdown"
      defaultMonth={new Date(2019, 5, 1)}
      startMonth={new Date(2000, 0)}
      endMonth={new Date(2030, 11)}
      className="rounded-lg border"
    />
  );
}
