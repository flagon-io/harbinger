"use client";

import { useState } from "react";

import { Calendar } from "@harbinger/ui/components/ui/calendar";

export default function CalendarDemo() {
  const [date, setDate] = useState<Date | undefined>(new Date(2026, 11, 8));
  return (
    <Calendar
      mode="single"
      selected={date}
      onSelect={setDate}
      defaultMonth={new Date(2026, 11, 1)}
      className="rounded-lg border"
    />
  );
}
