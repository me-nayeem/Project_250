import "server-only";
import type { Role } from "@/generated/prisma/enums";
import { goFetch, GoUnavailableError, toDate } from "@/lib/go-api";
import type { ActionState } from "@/lib/prisma-errors";
import type { AuditLogListItem } from "@/lib/audit-data";
import type { StaffUserListItem, StudentManagementListItem } from "@/lib/user-data";

type Paged = { total: number; page: number; pageSize: number; totalPages: number };

function toActionState(body: { success: boolean; error?: string }): ActionState {
  return body.success
    ? { success: true }
    : { success: false, error: body.error ?? "Something went wrong. Please try again." };
}

function assertReadOk(body: { success: boolean; error?: string }, label: string) {
  if (!body.success) {
    throw new GoUnavailableError(`${label} failed: ${body.error ?? "unknown error"}`);
  }
}

export async function changeUserRoleViaGo(input: {
  actorId: string;
  userId: string;
  newRole: Role;
}): Promise<ActionState> {
  const { body } = await goFetch("/admin/users/role", { method: "POST", body: input });
  return toActionState(body);
}

export async function setUserActiveViaGo(input: {
  actorId: string;
  userId: string;
  isActive: boolean;
}): Promise<ActionState> {
  const { body } = await goFetch("/admin/users/active", { method: "POST", body: input });
  return toActionState(body);
}

export async function searchAuditLogViaGo(params: {
  entityType?: string;
  action?: string;
  page: number;
}): Promise<Paged & { logs: AuditLogListItem[] }> {
  const { body } = await goFetch<
    Paged & { logs: (Omit<AuditLogListItem, "createdAt"> & { createdAt: string })[] }
  >("/admin/audit-log", { query: params });
  assertReadOk(body, "audit log");
  return {
    logs: body.logs.map((log) => ({ ...log, createdAt: toDate(log.createdAt) })),
    total: body.total,
    page: body.page,
    pageSize: body.pageSize,
    totalPages: body.totalPages,
  };
}

export async function searchStaffUsersViaGo(
  query: string,
  page: number
): Promise<Paged & { users: StaffUserListItem[] }> {
  const { body } = await goFetch<
    Paged & { users: (Omit<StaffUserListItem, "createdAt"> & { createdAt: string })[] }
  >("/admin/users", { query: { q: query, page } });
  assertReadOk(body, "staff user search");
  return {
    users: body.users.map((u) => ({ ...u, createdAt: toDate(u.createdAt) })),
    total: body.total,
    page: body.page,
    pageSize: body.pageSize,
    totalPages: body.totalPages,
  };
}

export async function searchStudentsViaGo(
  query: string,
  page: number
): Promise<Paged & { students: StudentManagementListItem[] }> {
  const { body } = await goFetch<
    Paged & {
      students: (Omit<StudentManagementListItem, "currentPeriodEnd"> & {
        currentPeriodEnd: string | null;
      })[];
    }
  >("/manager/students", { query: { q: query, page } });
  assertReadOk(body, "student search");
  return {
    students: body.students.map((s) => ({ ...s, currentPeriodEnd: toDate(s.currentPeriodEnd) })),
    total: body.total,
    page: body.page,
    pageSize: body.pageSize,
    totalPages: body.totalPages,
  };
}
