import { NewTabLink } from "@harbinger/ui/components/new-tab-link";

// In a sentence, styled as the text's links are: the arrow says it opens a new tab, and a screen reader hears it.
export default function NewTabLinkDemo() {
  return (
    <p className="max-w-measure text-sm text-muted-foreground">
      Questions? Ask in the{" "}
      <NewTabLink href="https://example.com/community" className="text-foreground underline underline-offset-4">
        community chat
      </NewTabLink>
      , where the team and other people using Harbinger help each other.
    </p>
  );
}
