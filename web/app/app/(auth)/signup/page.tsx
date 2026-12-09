import type { Metadata } from "next";

import { publicPage } from "@harbinger/ui/lib/metadata";

import { AuthPage } from "../_auth/auth-page";

export const metadata: Metadata = publicPage({ title: "Create your account", path: "/signup" });

export default function Signup({ searchParams }: PageProps<"/signup">) {
  return <AuthPage mode="signup" searchParams={searchParams} />;
}
