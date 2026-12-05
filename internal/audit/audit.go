package audit

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"study-tracker/internal/db"
)

var Actions = []string{
	"CREATE", "UPDATE", "DELETE", "ARCHIVE", "ROLE_CHANGED", "ACTIVATED", "DEACTIVATED",
	"RECONCILED", "DISPUTE_RESOLVED", "MANUAL_ADJUSTMENT",
}

var EntityTypes = []string{
	"User", "Track", "Subject", "Paper", "Chapter", "Topic", "ChapterPlaylist", "ChapterSpecialVideo",
	"OfficialNote", "Quiz", "QuizQuestion", "ExamResult", "PointRule", "Plan", "PaidBatch",
	"Subscription", "ChapterTip", "ChapterPlaylistVideo", "Feedback",
}

func IsAction(v string) bool     { return slices.Contains(Actions, v) }
func IsEntityType(v string) bool { return slices.Contains(EntityTypes, v) }

type Entry struct {
	ActorID    string
	Action     string
	EntityType string
	EntityID   string
	Metadata   any
}

func Log(ctx context.Context, tx pgx.Tx, e Entry) error {
	if !IsAction(e.Action) {
		return fmt.Errorf("audit: unknown action %q", e.Action)
	}
	if !IsEntityType(e.EntityType) {
		return fmt.Errorf("audit: unknown entity type %q", e.EntityType)
	}

	var metadata *string
	if e.Metadata != nil {
		raw, err := json.Marshal(e.Metadata)
		if err != nil {
			return fmt.Errorf("audit: marshal metadata: %w", err)
		}
		s := string(raw)
		metadata = &s
	}

	_, err := tx.Exec(ctx, `
		INSERT INTO "AuditLog" ("id", "adminId", "action", "entityType", "entityId", "metadata", "createdAt")
		VALUES ($1, $2, $3, $4, $5, $6::jsonb, `+db.NowUTC+`)`,
		db.NewID(), e.ActorID, e.Action, e.EntityType, e.EntityID, metadata)
	if err != nil {
		return fmt.Errorf("audit: insert: %w", err)
	}
	return nil
}

const PageSize = 25

type Admin struct {
	ID    string  `json:"id"`
	Name  *string `json:"name"`
	Email *string `json:"email"`
}

type ListItem struct {
	ID         string          `json:"id"`
	AdminID    string          `json:"adminId"`
	Action     string          `json:"action"`
	EntityType string          `json:"entityType"`
	EntityID   string          `json:"entityId"`
	Metadata   json.RawMessage `json:"metadata"`
	CreatedAt  time.Time       `json:"createdAt"`
	Admin      Admin           `json:"admin"`
}

type Filter struct {
	EntityType string
	Action     string
	Page       int
}

type Page struct {
	Logs       []ListItem `json:"logs"`
	Total      int        `json:"total"`
	Page       int        `json:"page"`
	PageSize   int        `json:"pageSize"`
	TotalPages int        `json:"totalPages"`
}

func List(ctx context.Context, q db.DBTX, f Filter) (Page, error) {
	page := max(1, f.Page)

	var entityType, action *string
	if IsEntityType(f.EntityType) {
		entityType = &f.EntityType
	}
	if IsAction(f.Action) {
		action = &f.Action
	}

	const where = `($1::text IS NULL OR a."entityType" = $1) AND ($2::text IS NULL OR a."action" = $2)`

	var total int
	if err := q.QueryRow(ctx, `SELECT count(*) FROM "AuditLog" a WHERE `+where, entityType, action).Scan(&total); err != nil {
		return Page{}, fmt.Errorf("audit: count: %w", err)
	}

	rows, err := q.Query(ctx, `
		SELECT a."id", a."adminId", a."action", a."entityType", a."entityId", a."metadata", a."createdAt",
		       u."id", u."name", u."email"
		FROM "AuditLog" a
		JOIN "User" u ON u."id" = a."adminId"
		WHERE `+where+`
		ORDER BY a."createdAt" DESC
		LIMIT $3 OFFSET $4`,
		entityType, action, PageSize, (page-1)*PageSize)
	if err != nil {
		return Page{}, fmt.Errorf("audit: list: %w", err)
	}
	defer rows.Close()

	logs := make([]ListItem, 0, PageSize)
	for rows.Next() {
		var item ListItem
		var metadata []byte
		if err := rows.Scan(&item.ID, &item.AdminID, &item.Action, &item.EntityType, &item.EntityID, &metadata,
			&item.CreatedAt, &item.Admin.ID, &item.Admin.Name, &item.Admin.Email); err != nil {
			return Page{}, fmt.Errorf("audit: scan: %w", err)
		}
		if metadata == nil {
			item.Metadata = json.RawMessage("null")
		} else {
			item.Metadata = json.RawMessage(metadata)
		}
		logs = append(logs, item)
	}
	if err := rows.Err(); err != nil {
		return Page{}, fmt.Errorf("audit: rows: %w", err)
	}

	return Page{
		Logs:       logs,
		Total:      total,
		Page:       page,
		PageSize:   PageSize,
		TotalPages: TotalPages(total, PageSize),
	}, nil
}

func TotalPages(total, pageSize int) int {
	return max(1, (total+pageSize-1)/pageSize)
}
