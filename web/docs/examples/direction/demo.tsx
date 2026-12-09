import { DirectionProvider } from "@harbinger/ui/components/ui/direction";
import { Slider } from "@harbinger/ui/components/ui/slider";
import { Tabs, TabsList, TabsTrigger } from "@harbinger/ui/components/ui/tabs";

// Right to left: `dir` on the element lays it out, and DirectionProvider tells Base UI's components, so their arrow
// keys and positions follow (here, the slider fills from the right).
export default function DirectionDemo() {
  return (
    <DirectionProvider direction="rtl">
      <div dir="rtl" className="flex w-full max-w-sm flex-col items-start gap-6">
        <Tabs defaultValue="one">
          <TabsList>
            <TabsTrigger value="one">الأول</TabsTrigger>
            <TabsTrigger value="two">الثاني</TabsTrigger>
            <TabsTrigger value="three">الثالث</TabsTrigger>
          </TabsList>
        </Tabs>
        <p id="direction-slider" className="text-sm">
          المستوى
        </p>
        <Slider defaultValue={[30]} aria-labelledby="direction-slider" className="w-full" />
      </div>
    </DirectionProvider>
  );
}
