import { redirect } from "next/navigation";
import { getCurrentUser } from "@/lib/dal";

export default async function Home() {
  const user = await getCurrentUser();

  if (user?.role === "ADMIN") redirect("/admin");
  if (user?.role === "MANAGER") redirect("/manager");
  redirect("/dashboard");
}
