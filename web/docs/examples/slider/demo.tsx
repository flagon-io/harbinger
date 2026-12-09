"use client";

import { useState } from "react";

import { FormField } from "@harbinger/ui/components/form-field";
import { Slider } from "@harbinger/ui/components/ui/slider";

// The label's own id names the slider: a label can't point at it with for/id, since its thumb is inside.
export default function SliderDemo() {
  const [days, setDays] = useState(30);
  return (
    <div className="w-full max-w-sm">
      <FormField
        label={<span id="slider-demo-label">Keep deleted records for</span>}
        description={`${days} days, then they're gone for good.`}
      >
        {(control) => (
          <Slider
            {...control}
            aria-labelledby="slider-demo-label"
            min={7}
            max={90}
            value={days}
            onValueChange={(value) => setDays(value as number)}
          />
        )}
      </FormField>
    </div>
  );
}
