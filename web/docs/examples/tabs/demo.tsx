import { Tabs, TabsContent, TabsList, TabsTrigger } from "@harbinger/ui/components/ui/tabs";

export default function TabsDemo() {
  return (
    <Tabs defaultValue="overview" className="w-full max-w-md">
      <TabsList>
        <TabsTrigger value="overview">Overview</TabsTrigger>
        <TabsTrigger value="activity">Activity</TabsTrigger>
        <TabsTrigger value="files">Files</TabsTrigger>
      </TabsList>
      <TabsContent value="overview" className="text-muted-foreground">
        Acme Supply&apos;s details: its owner, its members and when it was created.
      </TabsContent>
      <TabsContent value="activity" className="text-muted-foreground">
        What changed in the workspace, newest first.
      </TabsContent>
      <TabsContent value="files" className="text-muted-foreground">
        Everything uploaded to the workspace.
      </TabsContent>
    </Tabs>
  );
}
