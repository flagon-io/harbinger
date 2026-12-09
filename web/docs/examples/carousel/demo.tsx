"use client";

import { Card, CardContent } from "@harbinger/ui/components/ui/card";
import {
  Carousel,
  CarouselContent,
  CarouselItem,
  CarouselNext,
  CarouselPrevious,
} from "@harbinger/ui/components/ui/carousel";

const steps = ["Name your workspace", "Invite your people", "Bring in your records"];

// A short run of slides, one at a time: here, getting started. The buttons sit outside it, so it leaves room either
// side for them (6rem), or a phone would scroll sideways.
export default function CarouselDemo() {
  return (
    <Carousel aria-label="Getting started" className="w-[calc(100%-6rem)] max-w-xs">
      <CarouselContent>
        {steps.map((step, i) => (
          <CarouselItem key={step} aria-label={`${i + 1} of ${steps.length}`}>
            <Card>
              <CardContent className="flex aspect-video flex-col items-center justify-center gap-2 text-center">
                <span className="text-sm text-muted-foreground">Step {i + 1}</span>
                <span className="text-lg font-medium">{step}</span>
              </CardContent>
            </Card>
          </CarouselItem>
        ))}
      </CarouselContent>
      <CarouselPrevious />
      <CarouselNext />
    </Carousel>
  );
}
