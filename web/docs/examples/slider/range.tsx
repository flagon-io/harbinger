"use client";

import { useState } from "react";

import { FormField } from "@harbinger/ui/components/form-field";
import { Slider } from "@harbinger/ui/components/ui/slider";

// Two thumbs: a range. Each is its own stop for the keyboard.
export default function SliderRange() {
  const [range, setRange] = useState([9, 17]);
  return (
    <div className="w-full max-w-sm">
      <FormField
        label={<span id="slider-range-label">Working hours</span>}
        description={`From ${range[0]}:00 to ${range[1]}:00.`}
      >
        {(control) => (
          <Slider
            {...control}
            aria-labelledby="slider-range-label"
            min={0}
            max={24}
            value={range}
            onValueChange={(value) => setRange(value as number[])}
          />
        )}
      </FormField>
    </div>
  );
}
