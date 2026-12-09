import { ActivityIcon, FileIcon, InfoIcon } from "lucide-react";

import { Tabs, TabsList, TabsTrigger } from "@harbinger/ui/components/ui/tabs";

export default function TabsWithIcons() {
  return (
    <Tabs defaultValue="details">
      <TabsList>
        <TabsTrigger value="details">
          <InfoIcon data-icon="inline-start" />
          Details
        </TabsTrigger>
        <TabsTrigger value="activity">
          <ActivityIcon data-icon="inline-start" />
          Activity
        </TabsTrigger>
        <TabsTrigger value="files" disabled>
          <FileIcon data-icon="inline-start" />
          Files
        </TabsTrigger>
      </TabsList>
    </Tabs>
  );
}
