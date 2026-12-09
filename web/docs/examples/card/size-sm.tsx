import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@harbinger/ui/components/ui/card";

export default function CardSizeSm() {
  return (
    <Card size="sm" className="w-full">
      <CardHeader>
        <CardTitle>Open records</CardTitle>
        <CardDescription>Across every workspace</CardDescription>
      </CardHeader>
      <CardContent>
        <p className="text-2xl font-semibold tabular-nums">128</p>
      </CardContent>
    </Card>
  );
}
