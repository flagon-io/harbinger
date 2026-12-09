"use client";

import { useEffect, useState } from "react";

import { Button } from "@harbinger/ui/components/ui/button";
import { Progress, ProgressLabel, ProgressValue } from "@harbinger/ui/components/ui/progress";

// A file uploading, its progress live, and a way to start again once it's done.
export default function ProgressUpload() {
  const [value, setValue] = useState(0);
  useEffect(() => {
    if (value >= 100) {
      return;
    }
    const tick = setTimeout(() => setValue((v) => Math.min(100, v + 7)), 200);
    return () => clearTimeout(tick);
  }, [value]);
  return (
    <div className="flex w-full max-w-sm flex-col gap-3">
      <Progress value={value}>
        <ProgressLabel>records.csv</ProgressLabel>
        <ProgressValue />
      </Progress>
      {value >= 100 && (
        <Button size="sm" variant="outline" className="self-end" onClick={() => setValue(0)}>
          Upload again
        </Button>
      )}
    </div>
  );
}
