import { LocalTime } from "@harbinger/ui/components/local-time";
import { FactList } from "@harbinger/ui/components/settings-section";

// A session's facts: every moment the API sends (UTC, RFC 3339) shown in the reader's own zone.
export default function LocalTimeInAFactList() {
  return (
    <div className="w-full">
      <FactList
        facts={[
          ["Signed in", <LocalTime key="in" value="2026-11-28T14:12:00Z" withTime />],
          ["Last active", <LocalTime key="active" value="2026-12-08T09:30:00Z" withTime />],
          ["Expires", <LocalTime key="expires" value="2027-01-07T14:12:00Z" />],
        ]}
      />
    </div>
  );
}
