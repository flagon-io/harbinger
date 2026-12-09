import type { Metadata } from "next";

import { publicPage } from "@/lib/metadata";

import { AuthPage } from "../_auth/auth-page";

export const metadata: Metadata = publicPage({ title: "Sign in", path: "/login" });

export default function Login() {
  return <AuthPage mode="login" />;
}
