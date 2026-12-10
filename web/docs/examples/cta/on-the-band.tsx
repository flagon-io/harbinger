import { cta } from "@harbinger/ui/components/cta";

export default function CtaOnTheBand() {
  return (
    <div className="flex w-full flex-wrap gap-3 band-field p-8">
      <a href="#apps" className={cta("band")}>
        See the apps
      </a>
      <a href="#extend" className={cta("band-secondary")}>
        About extending it
      </a>
    </div>
  );
}
