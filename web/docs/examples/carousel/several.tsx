"use client";

import { Card, CardContent } from "@harbinger/ui/components/ui/card";
import {
  Carousel,
  CarouselContent,
  CarouselItem,
  CarouselNext,
  CarouselPrevious,
} from "@harbinger/ui/components/ui/carousel";

const templates = ["Contacts", "Tasks", "Projects", "Files", "Notes", "Requests"];

// Several to a view: basis-1/3 on each item. align "start" keeps the first flush with the edge.
export default function CarouselSeveral() {
  return (
    <Carousel opts={{ align: "start" }} aria-label="Templates" className="w-[calc(100%-6rem)] max-w-sm">
      <CarouselContent>
        {templates.map((t, i) => (
          <CarouselItem key={t} className="basis-1/3" aria-label={`${i + 1} of ${templates.length}`}>
            <Card size="sm">
              <CardContent className="flex aspect-square items-center justify-center font-medium">{t}</CardContent>
            </Card>
          </CarouselItem>
        ))}
      </CarouselContent>
      <CarouselPrevious />
      <CarouselNext />
    </Carousel>
  );
}
