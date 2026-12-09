import { LocalTime } from "@harbinger/ui/components/local-time";
import { Avatar, AvatarFallback } from "@harbinger/ui/components/ui/avatar";
import { Badge } from "@harbinger/ui/components/ui/badge";
import {
  Table,
  TableBody,
  TableCaption,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@harbinger/ui/components/ui/table";

const members = [
  { id: "m1", name: "Sam Rivera", email: "sam@acme.example", role: "Owner", lastActive: "2026-12-08T09:30:00Z" },
  { id: "m2", name: "Priya Shah", email: "priya@acme.example", role: "Admin", lastActive: "2026-12-07T16:05:00Z" },
  { id: "m3", name: "Jordan Lee", email: "jordan@acme.example", role: "Member", lastActive: "2026-11-30T11:42:00Z" },
];

const initials = (name: string) =>
  name
    .split(" ")
    .map((part) => part[0])
    .join("");

// Acme Supply's members: who they are, their role, and when they were last here, in the reader's own time zone.
export default function TableDemo() {
  return (
    <Table>
      <TableCaption>Members of Acme Supply</TableCaption>
      <TableHeader>
        <TableRow>
          <TableHead>Name</TableHead>
          <TableHead>Role</TableHead>
          <TableHead className="text-right">Last active</TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        {members.map((m) => (
          <TableRow key={m.id}>
            <TableCell>
              <div className="flex items-center gap-3">
                <Avatar size="sm">
                  <AvatarFallback>{initials(m.name)}</AvatarFallback>
                </Avatar>
                <div className="flex flex-col">
                  <span className="font-medium">{m.name}</span>
                  <span className="text-muted-foreground">{m.email}</span>
                </div>
              </div>
            </TableCell>
            <TableCell>
              <Badge variant={m.role === "Owner" ? "default" : "secondary"}>{m.role}</Badge>
            </TableCell>
            <TableCell className="text-right text-muted-foreground">
              <LocalTime value={m.lastActive} />
            </TableCell>
          </TableRow>
        ))}
      </TableBody>
    </Table>
  );
}
