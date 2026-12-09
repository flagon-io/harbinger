"use client";

import { FormField } from "@harbinger/ui/components/form-field";
import { Slider } from "@harbinger/ui/components/ui/slider";

export default function SliderDisabled() {
  return (
    <div className="w-full">
      <FormField label={<span id="slider-disabled-label">Seats</span>} description="Set by your plan.">
        {(control) => <Slider {...control} aria-labelledby="slider-disabled-label" disabled defaultValue={40} />}
      </FormField>
    </div>
  );
}
