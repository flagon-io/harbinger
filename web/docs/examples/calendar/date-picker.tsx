"use client";

import { CalendarIcon } from "lucide-react";
import { useState } from "react";

import { FormField } from "@harbinger/ui/components/form-field";
import { Button } from "@harbinger/ui/components/ui/button";
import { Calendar } from "@harbinger/ui/components/ui/calendar";
import { Popover, PopoverContent, PopoverTrigger } from "@harbinger/ui/components/ui/popover";

// A date field: a button showing the date, opening the calendar in a popover. It closes once a day is picked.
export default function CalendarDatePicker() {
  const [open, setOpen] = useState(false);
  const [due, setDue] = useState<Date>();
  return (
    <div className="w-full max-w-sm">
      <FormField label="Due date" description="When the task should be done.">
        {(control) => (
          <Popover open={open} onOpenChange={setOpen}>
            <PopoverTrigger
              render={<Button {...control} variant="outline" className="w-full justify-between font-normal" />}
            >
              {due ? due.toLocaleDateString(undefined, { dateStyle: "medium" }) : "Pick a date"}
              <CalendarIcon data-icon="inline-end" aria-hidden />
            </PopoverTrigger>
            <PopoverContent className="w-auto p-0" align="start">
              <Calendar
                mode="single"
                selected={due}
                defaultMonth={due ?? new Date(2026, 11, 1)}
                onSelect={(day) => {
                  setDue(day);
                  setOpen(false);
                }}
              />
            </PopoverContent>
          </Popover>
        )}
      </FormField>
    </div>
  );
}
