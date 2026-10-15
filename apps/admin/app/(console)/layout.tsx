import { redirect } from "next/navigation";
import { AskBreno } from "@/components/ask-breno/AskBreno";
import { Shell } from "@/components/shell";
import { Unavailable } from "@/components/ui";
import { page } from "@/lib/server/api";

type Me = { email: string; role: string; must_change_password: boolean };

export default async function ConsoleLayout({ children }: { children: React.ReactNode }) {
  const me = await page<Me>("/me");
  if (!me.ok) {
    if (me.status === 401) redirect("/login");
    return <main className="mx-auto max-w-xl px-5 py-16"><Unavailable message={me.message} /></main>;
  }
  return (
    <Shell admin={me.data}>
      {children}
      <AskBreno
        endpoint="/api/admin/ask"
        storageKey="breno-ask-admin"
        docsBase={process.env.NEXT_PUBLIC_SITE_URL || "https://breno.ng"}
        suggestions={["What does the Overview screen tell me?", "How do I suspend a workspace?", "How do I grant coins?", "What does Ingestion show?"]}
      />
    </Shell>
  );
}
