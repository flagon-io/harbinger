import { Item, ItemContent, ItemDescription, ItemTitle } from "@harbinger/ui/components/ui/item";

export default function ItemOutline() {
  return (
    <Item variant="outline">
      <ItemContent>
        <ItemTitle>Acme Supply</ItemTitle>
        <ItemDescription>12 members</ItemDescription>
      </ItemContent>
    </Item>
  );
}
