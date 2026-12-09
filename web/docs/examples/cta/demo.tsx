import { cta } from "@harbinger/ui/components/cta";

export default function CtaDemo() {
  return (
    <div className="flex flex-wrap gap-3">
      <a href="#signup" className={cta()}>
        Get started free
      </a>
      <a href="#modules" className={cta("secondary")}>
        See the modules
      </a>
    </div>
  );
}
