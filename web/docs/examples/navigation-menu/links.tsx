"use client";

import {
  NavigationMenu,
  NavigationMenuItem,
  NavigationMenuLink,
  NavigationMenuList,
  navigationMenuTriggerStyle,
} from "@harbinger/ui/components/ui/navigation-menu";

// Links alone, the current one marked `active` (aria-current="page").
export default function NavigationMenuLinks() {
  return (
    <NavigationMenu>
      <NavigationMenuList>
        {["Overview", "Pricing", "Security"].map((label, i) => (
          <NavigationMenuItem key={label}>
            <NavigationMenuLink href="#" active={i === 0} className={navigationMenuTriggerStyle()}>
              {label}
            </NavigationMenuLink>
          </NavigationMenuItem>
        ))}
      </NavigationMenuList>
    </NavigationMenu>
  );
}
