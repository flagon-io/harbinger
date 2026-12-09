import { ChevronRightIcon, ShieldIcon } from "lucide-react";
import Link from "next/link";

import {
  Item,
  ItemActions,
  ItemContent,
  ItemDescription,
  ItemMedia,
  ItemTitle,
} from "@harbinger/ui/components/ui/item";

// A whole row that goes somewhere: the Item renders as the link, so the row is one target with one name.
export default function ItemAsLink() {
  return (
    <Item variant="outline" className="max-w-lg" render={<Link href="/design-system/components/item" />}>
      <ItemMedia variant="icon">
        <ShieldIcon aria-hidden />
      </ItemMedia>
      <ItemContent>
        <ItemTitle>Security</ItemTitle>
        <ItemDescription>Password, two-step verification and sessions</ItemDescription>
      </ItemContent>
      <ItemActions>
        <ChevronRightIcon aria-hidden className="size-4 text-muted-foreground" />
      </ItemActions>
    </Item>
  );
}
