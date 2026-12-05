package admin

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"study-tracker/internal/db"
)

type lockedUser struct {
	ID       string
	Role     string
	IsActive bool
}

func lockAdminsAnd(ctx context.Context, tx pgx.Tx, ids ...string) (map[string]lockedUser, int, error) {
	rows, err := tx.Query(ctx, `
		SELECT "id", "role"::text, "isActive"
		FROM "User"
		WHERE "role" = 'ADMIN' OR "id" = ANY($1)
		ORDER BY "id"
		FOR UPDATE`, ids)
	if err != nil {
		return nil, 0, fmt.Errorf("lock users: %w", err)
	}
	defer rows.Close()

	byID := make(map[string]lockedUser)
	admins := 0
	for rows.Next() {
		var u lockedUser
		if err := rows.Scan(&u.ID, &u.Role, &u.IsActive); err != nil {
			return nil, 0, err
		}
		byID[u.ID] = u
		if u.Role == RoleAdmin {
			admins++
		}
	}
	return byID, admins, rows.Err()
}

func loadUserForUpdate(ctx context.Context, tx pgx.Tx, id string) (lockedUser, error) {
	var u lockedUser
	err := tx.QueryRow(ctx, `SELECT "id", "role"::text, "isActive" FROM "User" WHERE "id" = $1 FOR UPDATE`, id).
		Scan(&u.ID, &u.Role, &u.IsActive)
	return u, err
}

func updateRole(ctx context.Context, tx pgx.Tx, id, role string) error {
	tag, err := tx.Exec(ctx, `UPDATE "User" SET "role" = $2::"Role", "updatedAt" = `+db.NowUTC+` WHERE "id" = $1`, id, role)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}

func updateActive(ctx context.Context, tx pgx.Tx, id string, isActive bool) error {
	tag, err := tx.Exec(ctx, `UPDATE "User" SET "isActive" = $2, "updatedAt" = `+db.NowUTC+` WHERE "id" = $1`, id, isActive)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}

func containsPattern(q string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return "%" + r.Replace(q) + "%"
}

func searchStaffUsers(ctx context.Context, q db.DBTX, query string, page int) ([]StaffUser, int, error) {
	var pattern *string
	if query != "" {
		p := containsPattern(query)
		pattern = &p
	}
	const where = `($1::text IS NULL OR u."email" ILIKE $1 OR u."name" ILIKE $1)`

	var total int
	if err := q.QueryRow(ctx, `SELECT count(*) FROM "User" u WHERE `+where, pattern).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count users: %w", err)
	}

	rows, err := q.Query(ctx, `
		SELECT u."id", u."name", u."email", u."role"::text, u."isActive", u."createdAt"
		FROM "User" u
		WHERE `+where+`
		ORDER BY u."createdAt" DESC
		LIMIT $2 OFFSET $3`, pattern, PageSize, (page-1)*PageSize)
	if err != nil {
		return nil, 0, fmt.Errorf("list users: %w", err)
	}
	defer rows.Close()

	users := make([]StaffUser, 0, PageSize)
	for rows.Next() {
		var u StaffUser
		if err := rows.Scan(&u.ID, &u.Name, &u.Email, &u.Role, &u.IsActive, &u.CreatedAt); err != nil {
			return nil, 0, err
		}
		users = append(users, u)
	}
	return users, total, rows.Err()
}

func searchStudents(ctx context.Context, q db.DBTX, query string, page int, now time.Time) ([]StudentListItem, int, error) {
	var pattern *string
	if query != "" {
		p := containsPattern(query)
		pattern = &p
	}
	const where = `u."role" = 'STUDENT' AND ($1::text IS NULL OR u."email" ILIKE $1 OR u."name" ILIKE $1)`

	var total int
	if err := q.QueryRow(ctx, `
		SELECT count(*) FROM "StudentProfile" sp JOIN "User" u ON u."id" = sp."userId"
		WHERE `+where, pattern).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count students: %w", err)
	}

	rows, err := q.Query(ctx, `
		SELECT sp."id", u."id", u."name", u."email", sp."institutionName", sp."board"::text,
		       s."status"::text, s."currentPeriodEnd", s."paymentReference"
		FROM "StudentProfile" sp
		JOIN "User" u ON u."id" = sp."userId"
		LEFT JOIN "Subscription" s ON s."userId" = u."id"
		WHERE `+where+`
		ORDER BY sp."createdAt" DESC
		LIMIT $2 OFFSET $3`, pattern, PageSize, (page-1)*PageSize)
	if err != nil {
		return nil, 0, fmt.Errorf("list students: %w", err)
	}
	defer rows.Close()

	students := make([]StudentListItem, 0, PageSize)
	for rows.Next() {
		var (
			item  StudentListItem
			board *string
		)
		if err := rows.Scan(&item.StudentID, &item.UserID, &item.Name, &item.Email, &item.InstitutionName, &board,
			&item.SubscriptionStatus, &item.CurrentPeriodEnd, &item.PaymentReference); err != nil {
			return nil, 0, err
		}
		item.BoardLabel = FormatBoardLabel(board)
		item.IsProActive = IsSubscriptionActive(item.SubscriptionStatus, item.CurrentPeriodEnd, now)
		students = append(students, item)
	}
	return students, total, rows.Err()
}
