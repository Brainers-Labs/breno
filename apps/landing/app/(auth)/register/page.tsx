import type { Metadata } from "next";

import { RegisterForm } from "@/components/auth/register-form";

export const metadata: Metadata = {
  title: "Create your account",
  description: "Create a Breno account.",
  // A sign-up form is not a landing page; keep it out of the index.
  robots: { index: false, follow: true },
};

export default async function RegisterPage({
  searchParams,
}: {
  searchParams: Promise<{ redirect?: string | string[] }>;
}) {
  const params = await searchParams;
  const redirect =
    typeof params.redirect === "string" ? params.redirect : null;

  return <RegisterForm redirect={redirect} />;
}
