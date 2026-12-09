import type { Metadata } from "next";

import { publicPage } from "@harbinger/ui/lib/metadata";

import { AuthPage } from "../_auth/auth-page";

export const metadata: Metadata = publicPage({ title: "Sign in", path: "/login" });

export default function Login({ searchParams }: PageProps<"/login">) {
  return <AuthPage mode="login" searchParams={searchParams} />;
}
