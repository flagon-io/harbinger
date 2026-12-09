import { Card, CardDescription, CardHeader, CardTitle } from "@harbinger/ui/components/ui/card";

const stats = [
  { label: "Records this week", value: "214", change: "+12% on last week" },
  { label: "Open tasks", value: "37", change: "5 due today" },
  { label: "Members", value: "12", change: "2 invited" },
];

// A row of figures at the top of a workspace's overview: the number is the title, its label the description.
export default function CardStats() {
  return (
    <div className="grid w-full gap-4 sm:grid-cols-3">
      {stats.map((s) => (
        <Card key={s.label} size="sm">
          <CardHeader>
            <CardDescription>{s.label}</CardDescription>
            <CardTitle className="text-2xl font-semibold tabular-nums">{s.value}</CardTitle>
            <CardDescription>{s.change}</CardDescription>
          </CardHeader>
        </Card>
      ))}
    </div>
  );
}
