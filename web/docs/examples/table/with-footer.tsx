import {
  Table,
  TableBody,
  TableCell,
  TableFooter,
  TableHead,
  TableHeader,
  TableRow,
} from "@harbinger/ui/components/ui/table";

const rows = [
  { status: "Open", count: 128 },
  { status: "In review", count: 42 },
  { status: "Done", count: 913 },
];

// Numbers line up at the end of their column, and tabular-nums keeps their digits the same width.
export default function TableWithFooter() {
  return (
    <Table>
      <TableHeader>
        <TableRow>
          <TableHead>Status</TableHead>
          <TableHead className="text-right">Records</TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        {rows.map((r) => (
          <TableRow key={r.status}>
            <TableCell>{r.status}</TableCell>
            <TableCell className="text-right tabular-nums">{r.count.toLocaleString("en-US")}</TableCell>
          </TableRow>
        ))}
      </TableBody>
      <TableFooter>
        <TableRow>
          <TableCell>Total</TableCell>
          <TableCell className="text-right tabular-nums">
            {rows.reduce((sum, r) => sum + r.count, 0).toLocaleString("en-US")}
          </TableCell>
        </TableRow>
      </TableFooter>
    </Table>
  );
}
