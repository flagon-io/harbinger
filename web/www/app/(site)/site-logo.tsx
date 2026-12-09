import { LogoMark } from "@harbinger/ui/components/logo-mark";
import { Wordmark } from "@harbinger/ui/components/wordmark";

/**
 * The site header's logo, inside its link home: the full lockup from sm (640 pixels) up, where there's room and the
 * name is still to be learned; below it, on a phone, the mark alone, which names the link "Harbinger home". Only one
 * of the two is ever displayed, so the link is never named twice. The mark is in the brand's mark color (--mark), the
 * name in the text's.
 */
export function SiteLogo() {
  return (
    <>
      <Wordmark markColor="var(--mark)" className="max-sm:hidden" />
      <LogoMark size={28} title="Harbinger home" className="text-mark sm:hidden" />
    </>
  );
}
