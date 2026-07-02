import { redirect } from "next/navigation";

export default function RootPage() {
  // Redirect root path immediately to the primary dashboard endpoint
  redirect("/dashboard");
}
