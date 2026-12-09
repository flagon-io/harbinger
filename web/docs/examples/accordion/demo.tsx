import { Accordion, AccordionContent, AccordionItem, AccordionTrigger } from "@harbinger/ui/components/ui/accordion";

export default function AccordionDemo() {
  return (
    <Accordion defaultValue={["roles"]} className="max-w-md">
      <AccordionItem value="roles">
        <AccordionTrigger>What can a member do?</AccordionTrigger>
        <AccordionContent>
          See and change the workspace&apos;s records. Only owners invite people, change roles or delete the workspace.
        </AccordionContent>
      </AccordionItem>
      <AccordionItem value="leave">
        <AccordionTrigger>What happens when someone leaves?</AccordionTrigger>
        <AccordionContent>They lose access at once. What they made stays in the workspace.</AccordionContent>
      </AccordionItem>
      <AccordionItem value="many">
        <AccordionTrigger>Can I be in more than one workspace?</AccordionTrigger>
        <AccordionContent>Yes. Switch between them from the top of the sidebar.</AccordionContent>
      </AccordionItem>
    </Accordion>
  );
}
