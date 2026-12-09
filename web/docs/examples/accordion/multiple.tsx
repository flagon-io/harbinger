import { Accordion, AccordionContent, AccordionItem, AccordionTrigger } from "@harbinger/ui/components/ui/accordion";

// `multiple` lets several stay open at once, for sections read side by side.
export default function AccordionMultiple() {
  return (
    <Accordion multiple defaultValue={["contact", "address"]} className="max-w-md">
      <AccordionItem value="contact">
        <AccordionTrigger>Contact</AccordionTrigger>
        <AccordionContent>Sam Rivera · sam@acme.example</AccordionContent>
      </AccordionItem>
      <AccordionItem value="address">
        <AccordionTrigger>Address</AccordionTrigger>
        <AccordionContent>12 Harbor Road, Springfield</AccordionContent>
      </AccordionItem>
      <AccordionItem value="notes" disabled>
        <AccordionTrigger>Notes (none yet)</AccordionTrigger>
        <AccordionContent />
      </AccordionItem>
    </Accordion>
  );
}
