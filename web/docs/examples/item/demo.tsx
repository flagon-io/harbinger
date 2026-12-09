"use client";

import { KeyRoundIcon } from "lucide-react";

import { ConfirmButton } from "@harbinger/ui/components/confirm-button";
import {
  Item,
  ItemActions,
  ItemContent,
  ItemDescription,
  ItemMedia,
  ItemTitle,
} from "@harbinger/ui/components/ui/item";

// A token, as a row of a list: what it is, a line about it, and what can be done to it at the end.
export default function ItemDemo() {
  return (
    <Item variant="outline" className="max-w-lg">
      <ItemMedia variant="icon">
        <KeyRoundIcon aria-hidden />
      </ItemMedia>
      <ItemContent>
        <ItemTitle id="token-deploy">Deploy script</ItemTitle>
        <ItemDescription>Read and write records · Used 2 hours ago</ItemDescription>
      </ItemContent>
      <ItemActions>
        <ConfirmButton
          label="Revoke"
          id="token-deploy-revoke"
          ariaLabelledBy="token-deploy-revoke token-deploy"
          title="Revoke “Deploy script”?"
          description="Anything using this token stops working at once. This can't be undone."
          confirm="Revoke token"
          action={async () => undefined}
        />
      </ItemActions>
    </Item>
  );
}
