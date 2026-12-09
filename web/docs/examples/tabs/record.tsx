"use client";

import { FactList } from "@harbinger/ui/components/settings-section";
import { Badge } from "@harbinger/ui/components/ui/badge";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@harbinger/ui/components/ui/tabs";

// A record's views, the line variant under its title: each panel a part of the same record.
export default function TabsRecord() {
  return (
    <div className="flex w-full flex-col gap-4">
      <div className="flex items-center gap-2">
        <h3 className="text-base font-semibold">Acme Supply</h3>
        <Badge variant="secondary">Active</Badge>
      </div>
      <Tabs defaultValue="details">
        <TabsList variant="line">
          <TabsTrigger value="details">Details</TabsTrigger>
          <TabsTrigger value="notes">Notes</TabsTrigger>
          <TabsTrigger value="activity">Activity</TabsTrigger>
        </TabsList>
        <TabsContent value="details" className="pt-2">
          <FactList
            facts={[
              ["Owner", "Sam Rivera"],
              ["Created", "Dec 8, 2026"],
              ["Members", "12"],
            ]}
          />
        </TabsContent>
        <TabsContent value="notes" className="pt-2 text-muted-foreground">
          No notes yet.
        </TabsContent>
        <TabsContent value="activity" className="pt-2 text-muted-foreground">
          Sam Rivera invited 2 people today.
        </TabsContent>
      </Tabs>
    </div>
  );
}
