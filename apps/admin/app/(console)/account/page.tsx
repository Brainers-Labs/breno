import { Notice, PageHeader } from "@/components/ui";
import { page } from "@/lib/server/api";
import { PasswordForm } from "./password-form";

export const dynamic = "force-dynamic";

export default async function Account({ searchParams }: { searchParams: Promise<{ must?: string }> }) {
  const sp = await searchParams;
  const me = await page<{ email: string; name: string; role: string; mfa_enabled: boolean }>("/me");
  return (
    <>
      <PageHeader title="Your account" />
      {sp.must && <div className="mb-4"><Notice kind="warn">You are using a one-time password. Choose your own to continue.</Notice></div>}
      {me.ok && (
        <dl className="mb-6 grid max-w-md grid-cols-[auto_1fr] gap-x-6 gap-y-1 text-sm">
          <dt className="text-secondary">Email</dt><dd>{me.data.email}</dd>
          <dt className="text-secondary">Role</dt><dd>{me.data.role}</dd>
          <dt className="text-secondary">Two-factor</dt><dd>{me.data.mfa_enabled ? "On" : "Off"}</dd>
        </dl>
      )}
      <PasswordForm />
    </>
  );
}
