import { KeyRoundIcon } from "lucide-react";

import { ListRow, SettingsList } from "@harbinger/ui/components/list-row";
import { StatusBadge } from "@harbinger/ui/components/status-badge";
import { Button } from "@harbinger/ui/components/ui/button";

const tokens = [
  { id: "t1", name: "Deploys", line: "Last used 2 hours ago · expires in 30 days", live: true },
  { id: "t2", name: "Old laptop", line: "Never used · expired 3 days ago", live: false },
];

// A bordered list of rows: what each thing is, its state as a badge beside its title, and its actions at the right.
export default function ListRowDemo() {
  return (
    <div className="w-full">
      <SettingsList label="Access tokens">
        {tokens.map((t) => (
          <ListRow
            key={t.id}
            icon={<KeyRoundIcon />}
            title={
              <>
                {t.name}
                <StatusBadge tone={t.live ? "live" : "settled"}>{t.live ? "Active" : "Expired"}</StatusBadge>
              </>
            }
            description={t.line}
            actions={
              <Button variant="outline" size="sm" aria-label={`Revoke ${t.name}`}>
                Revoke
              </Button>
            }
          />
        ))}
      </SettingsList>
    </div>
  );
}
