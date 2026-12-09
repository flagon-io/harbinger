"use client";

import { BookOpenIcon, KeyRoundIcon, UsersIcon } from "lucide-react";

import {
  NavigationMenu,
  NavigationMenuContent,
  NavigationMenuItem,
  NavigationMenuLink,
  NavigationMenuList,
  NavigationMenuTrigger,
  navigationMenuTriggerStyle,
} from "@harbinger/ui/components/ui/navigation-menu";

const guides = [
  { title: "Members and roles", description: "Who's in a workspace, and what they can do.", Icon: UsersIcon },
  { title: "Tokens", description: "Reach the API from a script or a server.", Icon: KeyRoundIcon },
  { title: "The API", description: "Everything Harbinger does, over HTTPS.", Icon: BookOpenIcon },
];

export default function NavigationMenuDemo() {
  return (
    <NavigationMenu>
      <NavigationMenuList>
        <NavigationMenuItem>
          <NavigationMenuTrigger>Guides</NavigationMenuTrigger>
          <NavigationMenuContent>
            <ul className="grid w-96 gap-1 p-2">
              {guides.map(({ title, description, Icon }) => (
                <li key={title}>
                  <NavigationMenuLink href="#" className="items-start">
                    <Icon className="mt-0.5" />
                    <span className="flex flex-col gap-0.5">
                      <span className="font-medium">{title}</span>
                      <span className="text-muted-foreground">{description}</span>
                    </span>
                  </NavigationMenuLink>
                </li>
              ))}
            </ul>
          </NavigationMenuContent>
        </NavigationMenuItem>
        <NavigationMenuItem>
          <NavigationMenuLink href="#" className={navigationMenuTriggerStyle()}>
            Changelog
          </NavigationMenuLink>
        </NavigationMenuItem>
      </NavigationMenuList>
    </NavigationMenu>
  );
}
