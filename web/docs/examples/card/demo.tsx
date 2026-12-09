import { Button } from "@harbinger/ui/components/ui/button";
import {
  Card,
  CardAction,
  CardContent,
  CardDescription,
  CardFooter,
  CardHeader,
  CardTitle,
} from "@harbinger/ui/components/ui/card";
import { Badge } from "@harbinger/ui/components/ui/badge";

// A workspace, as a card to pick from: its name, your role, what's in it, and the way in.
export default function CardDemo() {
  return (
    <Card className="w-full max-w-sm">
      <CardHeader>
        <CardTitle>Acme Supply</CardTitle>
        <CardDescription>acme-supply · Made Dec 1, 2026</CardDescription>
        <CardAction>
          <Badge variant="secondary">Owner</Badge>
        </CardAction>
      </CardHeader>
      <CardContent>
        <p className="text-muted-foreground">12 members, 1,083 records.</p>
      </CardContent>
      <CardFooter className="justify-end gap-2">
        <Button variant="outline" size="sm">
          Settings
        </Button>
        <Button size="sm">Open</Button>
      </CardFooter>
    </Card>
  );
}
