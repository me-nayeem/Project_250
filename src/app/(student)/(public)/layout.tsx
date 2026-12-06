import { getViewer } from "@/lib/viewer";
import { StudentFrame } from "@/components/student/student-frame";

export default async function StudentPublicLayout({ children }: { children: React.ReactNode }) {
  const viewer = await getViewer();
  return <StudentFrame viewer={viewer}>{children}</StudentFrame>;
}
