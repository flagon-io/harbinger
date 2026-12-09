"use client";

import { useEffect, useState } from "react";

import { Card, CardContent } from "@harbinger/ui/components/ui/card";
import {
  Carousel,
  type CarouselApi,
  CarouselContent,
  CarouselItem,
  CarouselNext,
  CarouselPrevious,
} from "@harbinger/ui/components/ui/carousel";

const files = ["Agreement.pdf", "Floor plan.png", "Price list.xlsx"];

// setApi hands over the carousel's API: here, to say which slide is showing, in a live region.
export default function CarouselWithCount() {
  const [api, setApi] = useState<CarouselApi>();
  const [current, setCurrent] = useState(1);
  useEffect(() => {
    if (!api) {
      return;
    }
    const update = () => setCurrent(api.selectedScrollSnap() + 1);
    update();
    api.on("select", update);
    return () => {
      api.off("select", update);
    };
  }, [api]);
  return (
    <div className="flex flex-col items-center gap-3">
      <Carousel setApi={setApi} aria-label="Attachments" className="w-[calc(100%-6rem)] max-w-xs">
        <CarouselContent>
          {files.map((f) => (
            <CarouselItem key={f}>
              <Card>
                <CardContent className="flex aspect-video items-center justify-center font-medium">{f}</CardContent>
              </Card>
            </CarouselItem>
          ))}
        </CarouselContent>
        <CarouselPrevious />
        <CarouselNext />
      </Carousel>
      <p className="text-muted-foreground" aria-live="polite">
        {current} of {files.length}
      </p>
    </div>
  );
}
