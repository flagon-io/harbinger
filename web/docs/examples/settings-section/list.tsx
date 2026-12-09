"use client";

import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { Button } from "@harbinger/ui/components/ui/button";
import { Item, ItemActions, ItemContent, ItemDescription, ItemTitle } from "@harbinger/ui/components/ui/item";

const members = [
  { id: "m1", name: "Sam Rivera", role: "Owner" },
  { id: "m2", name: "Alex Kim", role: "Member" },
];

// A bordered list, a row of shadcn's Item each, with the section's action at the heading's right.
export default function SettingsSectionList() {
  return (
    <div className="w-full">
      <SettingsSection
        id="members"
        title="Members"
        description="Everyone in Acme Supply, and what they can do."
        action={<Button size="sm">Invite people</Button>}
      >
        <ul aria-label="Members" className="flex flex-col rounded-lg border">
          {members.map((m) => (
            <Item key={m.id} render={<li />} className="rounded-none border-b-border last:border-b-transparent">
              <ItemContent>
                <ItemTitle id={`${m.id}-name`}>{m.name}</ItemTitle>
                <ItemDescription>{m.role}</ItemDescription>
              </ItemContent>
              <ItemActions>
                <Button variant="outline" size="sm" aria-label={`Change role for ${m.name}`}>
                  Change role
                </Button>
              </ItemActions>
            </Item>
          ))}
        </ul>
      </SettingsSection>
    </div>
  );
}
