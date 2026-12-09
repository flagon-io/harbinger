import { Avatar, AvatarFallback, AvatarGroup, AvatarGroupCount } from "@harbinger/ui/components/ui/avatar";

// Who's on a record, at a glance: the first few, then how many more. The group's label says it all for a screen reader.
export default function AvatarGroupExample() {
  return (
    <AvatarGroup role="img" aria-label="Sam Rivera, Priya Shah, Jordan Lee and 4 others">
      <Avatar>
        <AvatarFallback>SR</AvatarFallback>
      </Avatar>
      <Avatar>
        <AvatarFallback>PS</AvatarFallback>
      </Avatar>
      <Avatar>
        <AvatarFallback>JL</AvatarFallback>
      </Avatar>
      <AvatarGroupCount>+4</AvatarGroupCount>
    </AvatarGroup>
  );
}
