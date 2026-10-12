import { redirect } from "next/navigation";
import { APP_URL } from "@/lib/site";

export default async function RegisterPage({
  searchParams,
}: {
  searchParams: Promise<{ redirect?: string | string[] }>;
}) {
  const params = await searchParams;
  const target = typeof params.redirect === "string" ? `?redirect=${encodeURIComponent(params.redirect)}` : "";
  redirect(`${APP_URL}/register${target}`);
}
