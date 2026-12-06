import { requireUser } from "@/lib/dal";
import { getViewer } from "@/lib/viewer";
import { StudentFrame } from "@/components/student/student-frame";

export default async function StudentAppLayout({ children }: { children: React.ReactNode }) {
  await requireUser();
  const viewer = await getViewer();

  return <StudentFrame viewer={viewer}>{children}</StudentFrame>;
}
