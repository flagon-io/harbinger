"use client";

import { FormField } from "@harbinger/ui/components/form-field";
import { Slider } from "@harbinger/ui/components/ui/slider";

export default function SliderStep() {
  return (
    <div className="w-full">
      <FormField label={<span id="slider-step-label">Reminder, in minutes before</span>} description="In steps of 15.">
        {(control) => (
          <Slider {...control} aria-labelledby="slider-step-label" min={0} max={120} step={15} defaultValue={30} />
        )}
      </FormField>
    </div>
  );
}
