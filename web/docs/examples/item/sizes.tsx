import { FileTextIcon } from "lucide-react";

import { Item, ItemContent, ItemDescription, ItemMedia, ItemTitle } from "@harbinger/ui/components/ui/item";

export default function ItemSizes() {
  return (
    <div className="flex w-full max-w-md flex-col gap-3">
      {(["default", "sm", "xs"] as const).map((size) => (
        <Item key={size} size={size} variant="outline">
          <ItemMedia variant="icon">
            <FileTextIcon aria-hidden />
          </ItemMedia>
          <ItemContent>
            <ItemTitle>Supplier agreement</ItemTitle>
            <ItemDescription>Size {size}</ItemDescription>
          </ItemContent>
        </Item>
      ))}
    </div>
  );
}
