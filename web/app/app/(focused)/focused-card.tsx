import type { ReactNode } from "react";

import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@harbinger/ui/components/ui/card";

/**
 * A focused page's one task, centered in its column: a card with the page's title and a line on what it's for over
 * what it asks, as shadcn's blocks draw a form, and anything that isn't the task itself under it.
 */
export function FocusedCard({
  title,
  description,
  footer,
  children,
}: {
  title: ReactNode;
  description: ReactNode;
  footer?: ReactNode;
  children: ReactNode;
}) {
  return (
    <div className="flex flex-1 flex-col items-center px-4 pt-6 pb-8 sm:px-6 md:pt-12">
      <div className="flex w-full max-w-xl flex-col gap-6">
        <Card>
          <CardHeader>
            <CardTitle>
              <h1>{title}</h1>
            </CardTitle>
            <CardDescription>{description}</CardDescription>
          </CardHeader>
          <CardContent>{children}</CardContent>
        </Card>
        {footer}
      </div>
    </div>
  );
}
