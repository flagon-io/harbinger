import { ScrollingTable } from "../scroll-region";

// A component's props that matter, a row each: its name, its type, its default and what it does. Not every prop:
// where the surface is Base UI's or shadcn's, the page links to theirs for the rest. Styled as the page's tables are.
export interface Prop {
  name: string;
  type: string;
  default?: string;
  description: string;
}

export function PropsTable({
  props,
  of,
}: {
  props: Prop[];
  /** the part they're for, when a page has several */
  of?: string;
}) {
  return (
    <ScrollingTable className="w-full">
      {of && <caption className="pb-2 text-start font-mono text-sm text-foreground">{of}</caption>}
      <thead>
        <tr>
          <th scope="col">Prop</th>
          <th scope="col">Type</th>
          <th scope="col">Default</th>
          <th scope="col">What it does</th>
        </tr>
      </thead>
      <tbody>
        {props.map((p) => (
          <tr key={p.name}>
            <td className="align-top">
              <code className="whitespace-nowrap">{p.name}</code>
            </td>
            <td className="align-top">
              <code>{p.type}</code>
            </td>
            <td className="align-top">{p.default ? <code>{p.default}</code> : "—"}</td>
            <td className="align-top">{p.description}</td>
          </tr>
        ))}
      </tbody>
    </ScrollingTable>
  );
}
