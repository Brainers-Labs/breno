import type { Metadata } from "next";

import { LoginForm } from "@/components/auth/login-form";

export const metadata: Metadata = {
  title: "Log in",
  description: "Log in to Breno.",
  // A sign-in form is not a landing page; keep it out of the index.
  robots: { index: false, follow: true },
};

export default async function LoginPage({
  searchParams,
}: {
  searchParams: Promise<{ redirect?: string | string[] }>;
}) {
  const params = await searchParams;
  const redirect =
    typeof params.redirect === "string" ? params.redirect : null;

  return <LoginForm redirect={redirect} />;
}
