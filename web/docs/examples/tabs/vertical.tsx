import { Tabs, TabsContent, TabsList, TabsTrigger } from "@harbinger/ui/components/ui/tabs";

export default function TabsVertical() {
  return (
    <Tabs defaultValue="general" orientation="vertical" className="w-full">
      <TabsList>
        <TabsTrigger value="general">General</TabsTrigger>
        <TabsTrigger value="members">Members</TabsTrigger>
        <TabsTrigger value="billing">Billing</TabsTrigger>
      </TabsList>
      <TabsContent value="general" className="text-muted-foreground">
        The workspace&apos;s name and address.
      </TabsContent>
      <TabsContent value="members" className="text-muted-foreground">
        Who&apos;s in it.
      </TabsContent>
      <TabsContent value="billing" className="text-muted-foreground">
        Its plan.
      </TabsContent>
    </Tabs>
  );
}
