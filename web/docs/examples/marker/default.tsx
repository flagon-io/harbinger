import { UserPlusIcon } from "lucide-react";

import { Marker, MarkerContent, MarkerIcon } from "@harbinger/ui/components/ui/marker";

export default function MarkerDefault() {
  return (
    <Marker>
      <MarkerIcon>
        <UserPlusIcon />
      </MarkerIcon>
      <MarkerContent>Priya added Jordan</MarkerContent>
    </Marker>
  );
}
