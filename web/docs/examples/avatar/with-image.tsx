import { Avatar, AvatarFallback, AvatarImage } from "@harbinger/ui/components/ui/avatar";

// The picture someone uploaded, and their initials until it loads, or if it never does.
const picture =
  "data:image/svg+xml;utf8," +
  encodeURIComponent(
    '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 40 40"><rect width="40" height="40" fill="#e7a07a"/><circle cx="20" cy="16" r="7" fill="#fff8f2"/><rect x="8" y="26" width="24" height="14" rx="7" fill="#fff8f2"/></svg>',
  );

export default function AvatarWithImage() {
  return (
    <Avatar size="lg">
      <AvatarImage src={picture} alt="Priya Shah" />
      <AvatarFallback>PS</AvatarFallback>
    </Avatar>
  );
}
