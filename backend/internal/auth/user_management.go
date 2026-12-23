package auth

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

const (
	DefaultUsersPageLimit = 20
	MaxUsersPageLimit     = 100

	DefaultAuditPageLimit = 20
	MaxAuditPageLimit     = 100
)

var (
	ErrInvalidPagination       = errors.New("invalid pagination")
	ErrInvalidUserStatus       = errors.New("invalid account status")
	ErrInvalidStatusTransition = errors.New("invalid account status transition")
	ErrCannotModifyAdmin       = errors.New("cannot modify administrator account")
)

type UserPage struct {
	Users  []User
	Limit  int
	Offset int
	Total  int
}

type UserStatusUpdateResult struct {
	User            *User
	PreviousStatus  string
	RevokedSessions int
}

type RevokeSessionsResult struct {
	UserID          string
	RevokedSessions int
}

type AuditEvent struct {
	ID           int64
	Action       string
	ActorUserID  *string
	TargetUserID *string
	ResourceType string
	ResourceID   string
	Details      map[string]any
	CreatedAt    string
}

type AuditPage struct {
	Events []AuditEvent
	Limit  int
	Offset int
	Total  int
}

func validateUsersPagination(limit int, offset int) error {
	if limit < 1 || limit > MaxUsersPageLimit || offset < 0 {
		return ErrInvalidPagination
	}

	return nil
}

func validateAuditPagination(limit int, offset int) error {
	if limit < 1 || limit > MaxAuditPageLimit || offset < 0 {
		return ErrInvalidPagination
	}

	return nil
}

// ListUsers returns a bounded, stable page of account-management metadata.
func (s *Service) ListUsers(
	ctx context.Context,
	actorUserID string,
	limit int,
	offset int,
) (*UserPage, error) {
	if s.repo == nil {
		return nil, errors.New("account service unavailable")
	}

	if err := validateUsersPagination(limit, offset); err != nil {
		return nil, err
	}

	repo, err := s.adminRepository()
	if err != nil {
		return nil, err
	}

	actor, err := s.requireAdmin(ctx, repo, actorUserID)
	if err != nil {
		return nil, err
	}

	users, total, err := repo.ListUsers(ctx, actor.ID, limit, offset)
	if err != nil {
		return nil, err
	}

	return &UserPage{
		Users:  users,
		Limit:  limit,
		Offset: offset,
		Total:  total,
	}, nil
}

// GetManagedUser returns permitted account-management metadata for one user.
func (s *Service) GetManagedUser(
	ctx context.Context,
	actorUserID string,
	targetUserID string,
) (*User, error) {
	if s.repo == nil {
		return nil, errors.New("account service unavailable")
	}

	repo, err := s.adminRepository()
	if err != nil {
		return nil, err
	}

	actor, err := s.requireAdmin(ctx, repo, actorUserID)
	if err != nil {
		return nil, err
	}

	if strings.TrimSpace(targetUserID) == "" {
		return nil, ErrUserNotFound
	}

	return repo.GetManagedUser(ctx, actor.ID, targetUserID)
}

// UpdateUserStatus disables or re-enables a USER account. Disabling revokes
// every session and locks only that user's Vault. Re-enabling never restores
// revoked sessions. It shares authMu with login/password/recovery operations
// so a concurrent login cannot unlock a Vault after it has been disabled.
func (s *Service) UpdateUserStatus(
	ctx context.Context,
	actorUserID string,
	targetUserID string,
	targetStatus string,
) (*UserStatusUpdateResult, error) {
	s.authMu.Lock()
	defer s.authMu.Unlock()

	if s.repo == nil {
		return nil, errors.New("account service unavailable")
	}

	status := strings.TrimSpace(targetStatus)
	if status != "ACTIVE" && status != "DISABLED" {
		return nil, ErrInvalidUserStatus
	}

	repo, err := s.adminRepository()
	if err != nil {
		return nil, err
	}

	actor, err := s.requireAdmin(ctx, repo, actorUserID)
	if err != nil {
		return nil, err
	}

	if strings.TrimSpace(targetUserID) == "" {
		return nil, ErrUserNotFound
	}

	result, err := repo.UpdateUserStatus(ctx, actor.ID, targetUserID, status)
	if err != nil {
		return nil, err
	}

	if s.vault != nil &&
		(status == "DISABLED" || result.PreviousStatus == "DISABLED") {
		_ = s.vault.LockUser(targetUserID)
	}

	return result, nil
}

// RevokeUserSessions revokes every session belonging to one USER and locks
// only that user's Vault. It is serialized with login/password operations so
// a concurrent login cannot leave the disabled/revoked user's Vault unlocked.
func (s *Service) RevokeUserSessions(
	ctx context.Context,
	actorUserID string,
	targetUserID string,
) (*RevokeSessionsResult, error) {
	s.authMu.Lock()
	defer s.authMu.Unlock()

	if s.repo == nil {
		return nil, errors.New("account service unavailable")
	}

	repo, err := s.adminRepository()
	if err != nil {
		return nil, err
	}

	actor, err := s.requireAdmin(ctx, repo, actorUserID)
	if err != nil {
		return nil, err
	}

	if strings.TrimSpace(targetUserID) == "" {
		return nil, ErrUserNotFound
	}

	result, err := repo.RevokeSessionsForUser(ctx, actor.ID, targetUserID)
	if err != nil {
		return nil, err
	}

	if s.vault != nil {
		_ = s.vault.LockUser(targetUserID)
	}

	return result, nil
}

// ListAuditEvents returns a bounded, stable page of safe audit metadata.
// ADMIN accounts see all events; USER accounts see only events where they are
// the actor or the target. Secret values and private file metadata are never
// returned by the repository projection.
func (s *Service) ListAuditEvents(
	ctx context.Context,
	actorUserID string,
	limit int,
	offset int,
) (*AuditPage, error) {
	if s.repo == nil {
		return nil, errors.New("account service unavailable")
	}

	if err := validateAuditPagination(limit, offset); err != nil {
		return nil, err
	}

	repo, err := s.adminRepository()
	if err != nil {
		return nil, err
	}

	actorID := strings.TrimSpace(actorUserID)
	if actorID == "" {
		return nil, ErrUserNotActive
	}

	actor, err := repo.GetUserByID(ctx, actorID)
	if errors.Is(err, ErrUserNotFound) {
		return nil, ErrUserNotActive
	}
	if err != nil {
		return nil, fmt.Errorf("get audit actor: %w", err)
	}
	if actor.Status != "ACTIVE" {
		return nil, ErrUserNotActive
	}
	if actor.Role != "ADMIN" && actor.Role != "USER" {
		return nil, ErrAdminRequired
	}

	events, total, err := repo.ListAuditEvents(ctx, actor.ID, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("list audit events: %w", err)
	}

	return &AuditPage{
		Events: events,
		Limit:  limit,
		Offset: offset,
		Total:  total,
	}, nil
}
