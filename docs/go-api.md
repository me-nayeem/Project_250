# Go API (Tier 1)

A Go service (`cmd/api`, `internal/*`) now runs the Tier 1 backend logic. It uses
the same Postgres database as the Next.js app. Prisma (`prisma/schema.prisma`
and its migrations) is still the only owner of the schema; Go never migrates.

## What moved

| Next.js entry point (name and exports unchanged) | Go endpoint |
|---|---|
| `requestOtp` in `src/actions/auth.ts` | `POST /auth/request-otp` |
| Credentials `authorize()` in `src/lib/auth.ts` | `POST /auth/verify-otp` |
| `changeUserRole` / `setUserActive` in `src/actions/users.ts` | `POST /admin/users/role`, `POST /admin/users/active` |
| `searchStaffUsers` / `searchStudentsForManagement` in `src/lib/user-data.ts` | `GET /admin/users`, `GET /manager/students` |
| `searchAuditLog` in `src/lib/audit-data.ts` | `GET /admin/audit-log` |
| `completeOnboarding` in `src/actions/onboarding.ts` | `POST /student/onboarding` |
| `getStudentDashboardData` in `src/lib/student-data.ts` | `GET /student/dashboard` |
| (`src/app/api/health/route.ts` is unchanged) | `GET /health` (also pings the DB) |

NextAuth itself, sessions, Google sign-in, `requireUser` and `requireRole` all stay in Next.js.

## Switching it on and off

The bridge (`src/lib/go-api.ts`) is enabled only when **both** of these are set
in the Next.js environment:

```
GO_API_BASE_URL=http://localhost:8080
GO_INTERNAL_TOKEN=<same 32+ char secret as the Go service>
```

If either one is empty, every function runs its original Prisma code, exactly as before.

When the bridge is on, each call goes to Go first. If Go can't give a proper
answer, the original Prisma code (kept beside it as `...WithPrisma`) runs
instead. That covers: Go being down, a timeout, a wrong token, a non-JSON
response, or any 5xx. Go's 4xx answers are final. Examples: a wrong OTP code,
a validation error, the last-admin rule.

## Running the Go service

```
go run ./cmd/api            # from the repo root; reads .env for values not already set
```

The Go service needs these environment variables:

- `DATABASE_URL`: the same value Next.js uses. Prisma-only parameters such as
  `pgbouncer=true` are removed automatically, so the Supabase pooler URL works as-is.
- `GO_INTERNAL_TOKEN`: required, at least 32 characters. Every route except
  `/health` requires `Authorization: Bearer <token>`.
- `RESEND_API_KEY`, `EMAIL_FROM`, `UPSTASH_REDIS_REST_URL`,
  `UPSTASH_REDIS_REST_TOKEN`: required unless `APP_ENV=development`. In
  development mode, OTP codes are written to the log instead of emailed, and
  rate limits are kept in memory.
- `PORT` (default 8080) and `DB_MAX_CONNS` (default 5): optional.

The Go service must only be reachable by the Next.js server (a private network,
or at least behind the token). Never expose it to browsers.

## Rules the Go code keeps

- **IDs and `updatedAt`.** Prisma generates `@default(cuid())` ids and `@updatedAt`
  values in the client, not the database, so Go sets both itself (`db.NewID()`,
  `db.NowUTC`).
- **Timestamps.** Columns are `TIMESTAMP(3)` in UTC. Go computes "now" in SQL
  (`db.NowUTC`) rather than passing `time.Time` values.
- **Error messages.** These match `src/lib/prisma-errors.ts` word for word,
  because the UI shows them unchanged.
- **Staff mutations.** The actor is re-checked against the database: they must
  be an active `ADMIN`. A stale session belonging to a demoted admin gets
  "You don't have permission to do that."
