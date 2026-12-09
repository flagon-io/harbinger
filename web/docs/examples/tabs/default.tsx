import { Tabs, TabsList, TabsTrigger } from "@harbinger/ui/components/ui/tabs";

export default function TabsDefault() {
  return (
    <Tabs defaultValue="all">
      <TabsList>
        <TabsTrigger value="all">All</TabsTrigger>
        <TabsTrigger value="open">Open</TabsTrigger>
        <TabsTrigger value="done">Done</TabsTrigger>
      </TabsList>
    </Tabs>
  );
}
