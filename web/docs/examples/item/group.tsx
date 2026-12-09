import { Avatar, AvatarFallback } from "@harbinger/ui/components/ui/avatar";
import { Badge } from "@harbinger/ui/components/ui/badge";
import {
  Item,
  ItemContent,
  ItemDescription,
  ItemGroup,
  ItemMedia,
  ItemSeparator,
  ItemTitle,
} from "@harbinger/ui/components/ui/item";

const members = [
  { name: "Sam Rivera", email: "sam@acme.example", role: "Owner" },
  { name: "Priya Shah", email: "priya@acme.example", role: "Admin" },
  { name: "Jordan Lee", email: "jordan@acme.example", role: "Member" },
];

// A list of rows: ItemGroup is the list (role="list"), each Item one of it, separated by a rule.
export default function ItemGroupExample() {
  return (
    <ItemGroup className="max-w-lg gap-0 rounded-lg border">
      {members.map((m, i) => (
        <div key={m.email} role="listitem">
          {i > 0 && <ItemSeparator className="my-0" />}
          <Item size="sm">
            <ItemMedia>
              <Avatar>
                <AvatarFallback>
                  {m.name
                    .split(" ")
                    .map((p) => p[0])
                    .join("")}
                </AvatarFallback>
              </Avatar>
            </ItemMedia>
            <ItemContent>
              <ItemTitle>{m.name}</ItemTitle>
              <ItemDescription>{m.email}</ItemDescription>
            </ItemContent>
            <Badge variant="secondary">{m.role}</Badge>
          </Item>
        </div>
      ))}
    </ItemGroup>
  );
}
