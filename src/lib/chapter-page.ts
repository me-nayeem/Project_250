import "server-only";
import { notFound, redirect } from "next/navigation";
import { requireUser } from "@/lib/dal";
import { getStudentProfile, getChapterDetail } from "@/lib/student-data";
import { getViewer } from "@/lib/viewer";

export async function requireStudentChapter(chapterId: string) {
  const user = await requireUser();
  const profile = await getStudentProfile(user.id);

  if (!profile) {
    redirect("/onboarding");
  }

  const detail = await getChapterDetail(chapterId, profile.id, profile.trackId);

  if (!detail) {
    notFound();
  }

  return { user, profile, ...detail };
}

export async function getChapterForViewer(chapterId: string) {
  const viewer = await getViewer();
  const detail = viewer.trackId
    ? await getChapterDetail(chapterId, viewer.profile?.id ?? null, viewer.trackId)
    : null;

  if (!detail) {
    notFound();
  }

  return { viewer, ...detail };
}
