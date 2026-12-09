import { CompactFooter } from "@harbinger/ui/components/compact-footer";

export default function CompactFooterDemo() {
  return (
    <div className="w-full">
      <CompactFooter
        home="#"
        links={[
          { label: "Terms", href: "#terms" },
          { label: "Privacy", href: "#privacy" },
          { label: "Security", href: "#security" },
        ]}
      />
    </div>
  );
}
