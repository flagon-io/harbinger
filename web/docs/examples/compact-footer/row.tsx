import { CompactFooter } from "@harbinger/ui/components/compact-footer";

// The last row of a larger footer, as the marketing site's: the footer is the page's own, and the row its last line.
export default function CompactFooterRow() {
  return (
    <footer className="w-full">
      <p className="px-4 py-8 text-sm text-muted-foreground md:px-6">The rest of the page&apos;s footer.</p>
      <CompactFooter
        as="div"
        home="#"
        links={[
          { label: "Terms", href: "#terms" },
          { label: "Privacy", href: "#privacy" },
          { label: "Security", href: "#security" },
          { label: "MIT License", href: "#license" },
        ]}
      />
    </footer>
  );
}
