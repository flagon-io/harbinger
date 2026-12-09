import { Item, ItemContent, ItemDescription, ItemTitle } from "@harbinger/ui/components/ui/item";

export default function ItemMuted() {
  return (
    <Item variant="muted">
      <ItemContent>
        <ItemTitle>Acme Supply</ItemTitle>
        <ItemDescription>12 members</ItemDescription>
      </ItemContent>
    </Item>
  );
}
