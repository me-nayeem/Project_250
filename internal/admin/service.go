package admin

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"study-tracker/internal/apperr"
	"study-tracker/internal/audit"
	"study-tracker/internal/db"
)

const (
	RoleStudent = "STUDENT"
	RoleManager = "MANAGER"
	RoleAdmin   = "ADMIN"

	PageSize = 20
)

var errNotAdmin = apperr.Forbidden("You don't have permission to do that.")

func IsRole(v string) bool { return v == RoleStudent || v == RoleManager || v == RoleAdmin }

type StaffUser struct {
	ID        string    `json:"id"`
	Name      *string   `json:"name"`
	Email     *string   `json:"email"`
	Role      string    `json:"role"`
	IsActive  bool      `json:"isActive"`
	CreatedAt time.Time `json:"createdAt"`
}

type StudentListItem struct {
	StudentID          string     `json:"studentId"`
	UserID             string     `json:"userId"`
	Name               *string    `json:"name"`
	Email              *string    `json:"email"`
	InstitutionName    *string    `json:"institutionName"`
	BoardLabel         *string    `json:"boardLabel"`
	IsProActive        bool       `json:"isProActive"`
	SubscriptionStatus *string    `json:"subscriptionStatus"`
	CurrentPeriodEnd   *time.Time `json:"currentPeriodEnd"`
	PaymentReference   *string    `json:"paymentReference"`
}

type Service struct {
	pool *pgxpool.Pool
	now  func() time.Time
}

func NewService(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool, now: func() time.Time { return time.Now().UTC() }}
}

func (s *Service) ChangeUserRole(ctx context.Context, actorID, userID, newRole string) error {
	actorID, userID, newRole = strings.TrimSpace(actorID), strings.TrimSpace(userID), strings.TrimSpace(newRole)
	if actorID == "" || userID == "" {
		return apperr.BadRequest("Missing id.")
	}
	if !IsRole(newRole) {
		return apperr.BadRequest("Select a valid role.")
	}
	if userID == actorID {
		return apperr.BadRequest("You can't change your own role from this panel.")
	}

	err := db.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		locked, adminCount, err := lockAdminsAnd(ctx, tx, actorID, userID)
		if err != nil {
			return err
		}
		if actor, ok := locked[actorID]; !ok || actor.Role != RoleAdmin || !actor.IsActive {
			return errNotAdmin
		}
		target, ok := locked[userID]
		if !ok {
			return pgx.ErrNoRows
		}
		if err := checkLastAdmin(target.Role, newRole, adminCount); err != nil {
			return err
		}
		if err := updateRole(ctx, tx, userID, newRole); err != nil {
			return err
		}
		return audit.Log(ctx, tx, audit.Entry{
			ActorID:    actorID,
			Action:     "ROLE_CHANGED",
			EntityType: "User",
			EntityID:   userID,
			Metadata:   map[string]string{"from": target.Role, "to": newRole},
		})
	})
	if err != nil {
		return apperr.FromDB(err, "user")
	}
	return nil
}

func checkLastAdmin(currentRole, newRole string, adminCount int) error {
	if currentRole == RoleAdmin && newRole != RoleAdmin && adminCount <= 1 {
		return apperr.ErrLastAdmin
	}
	return nil
}

func (s *Service) SetUserActive(ctx context.Context, actorID, userID string, isActive bool) error {
	actorID, userID = strings.TrimSpace(actorID), strings.TrimSpace(userID)
	if actorID == "" || userID == "" {
		return apperr.BadRequest("Missing id.")
	}
	if userID == actorID && !isActive {
		return apperr.BadRequest("You can't deactivate your own account.")
	}

	err := db.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		actor, err := loadUserForUpdate(ctx, tx, actorID)
		if err != nil || actor.Role != RoleAdmin || !actor.IsActive {
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
			return errNotAdmin
		}
		if err := updateActive(ctx, tx, userID, isActive); err != nil {
			return err
		}
		action := "DEACTIVATED"
		if isActive {
			action = "ACTIVATED"
		}
		return audit.Log(ctx, tx, audit.Entry{
			ActorID:    actorID,
			Action:     action,
			EntityType: "User",
			EntityID:   userID,
			Metadata:   map[string]bool{"isActive": isActive},
		})
	})
	if err != nil {
		return apperr.FromDB(err, "user")
	}
	return nil
}

type StaffUsersPage struct {
	Users      []StaffUser `json:"users"`
	Total      int         `json:"total"`
	Page       int         `json:"page"`
	PageSize   int         `json:"pageSize"`
	TotalPages int         `json:"totalPages"`
}

func (s *Service) SearchStaffUsers(ctx context.Context, query string, page int) (StaffUsersPage, error) {
	page = max(1, page)
	users, total, err := searchStaffUsers(ctx, s.pool, query, page)
	if err != nil {
		return StaffUsersPage{}, apperr.FromDB(err, "user")
	}
	return StaffUsersPage{Users: users, Total: total, Page: page, PageSize: PageSize, TotalPages: audit.TotalPages(total, PageSize)}, nil
}

type StudentsPage struct {
	Students   []StudentListItem `json:"students"`
	Total      int               `json:"total"`
	Page       int               `json:"page"`
	PageSize   int               `json:"pageSize"`
	TotalPages int               `json:"totalPages"`
}

func (s *Service) SearchStudentsForManagement(ctx context.Context, query string, page int) (StudentsPage, error) {
	page = max(1, page)
	students, total, err := searchStudents(ctx, s.pool, query, page, s.now())
	if err != nil {
		return StudentsPage{}, apperr.FromDB(err, "student")
	}
	return StudentsPage{Students: students, Total: total, Page: page, PageSize: PageSize, TotalPages: audit.TotalPages(total, PageSize)}, nil
}

func FormatBoardLabel(board *string) *string {
	if board == nil || *board == "" {
		return nil
	}
	b := *board
	label := b[:1] + strings.ToLower(b[1:]) + " Board"
	return &label
}

func IsSubscriptionActive(status *string, currentPeriodEnd *time.Time, now time.Time) bool {
	if status == nil {
		return false
	}
	if *status != "ACTIVE" && *status != "TRIALING" {
		return false
	}
	if currentPeriodEnd != nil && currentPeriodEnd.Before(now) {
		return false
	}
	return true
}
