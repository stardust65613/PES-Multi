package auth

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"pes/backend/internal/audit"
	pescrypto "pes/backend/internal/crypto"

	"github.com/google/uuid"
)

const (
	InvitationLifetime  = 24 * time.Hour
	InvitationTokenSize = 32
)

var (
	ErrInvalidUsername        = errors.New("invalid username")
	ErrUsernameTaken          = errors.New("username already exists")
	ErrAdminRequired          = errors.New("admin privileges required")
	ErrInvitationExists       = errors.New("an outstanding invitation already exists for this user")
	ErrInvalidActivationInput = errors.New("invalid activation input")
	ErrVaultAlreadyExists     = errors.New("user Vault metadata already exists")
	ErrTargetUserNotPending   = errors.New("target user is not PENDING")

	ErrInvalidInvitation        = errors.New("invalid invitation")
	ErrInvitationNotOutstanding = fmt.Errorf("%w: not outstanding", ErrInvalidInvitation)
	ErrInvitationNotFound       = fmt.Errorf("%w: not found", ErrInvalidInvitation)
	ErrInvitationExpired        = fmt.Errorf("%w: expired", ErrInvalidInvitation)
	ErrInvitationRevoked        = fmt.Errorf("%w: revoked", ErrInvalidInvitation)
	ErrInvitationRedeemed       = fmt.Errorf("%w: redeemed", ErrInvalidInvitation)
	ErrInvitationUserNotFound   = fmt.Errorf("%w: user not found", ErrInvalidInvitation)
	ErrInvitationUserNotPending = fmt.Errorf("%w: user is not pending", ErrInvalidInvitation)
)

// Invitation represents one stored activation invitation record.
// TokenHash must never be returned to API clients.
type Invitation struct {
	ID         string
	UserID     string
	TokenHash  string
	CreatedBy  string
	ExpiresAt  string
	RedeemedAt string
	RevokedAt  string
	CreatedAt  string
}

type CreateUserInput struct {
	ActorUserID string
	Username    string
}

type CreateInvitationInput struct {
	ActorUserID  string
	TargetUserID string
}

type InvitationCreationResult struct {
	Invitation *Invitation
	Token      string
}

type InvitationValidation struct {
	Valid     bool
	ExpiresAt string
}

type ActivationInput struct {
	Token    string
	Password string
}

type ActivationResult struct {
	UserID      string
	Username    string
	Role        string
	Status      string
	CreatedAt   string
	RecoveryKey string
}

// ActivationRecord contains the precomputed credentials and Vault metadata
// committed atomically during activation.
type ActivationRecord struct {
	InvitationID string
	TokenHash    string
	UserID       string
	PasswordHash string
	PasswordSalt []byte
	Metadata     VaultMetadata
}

// AdminRepository defines the persistence operations required by account
// management, invitation lifecycle, and activation.
type AdminRepository interface {
	AuthRepository

	CreateManagedUser(
		ctx context.Context,
		actorUserID string,
		user User,
	) (*User, error)

	CreateInvitation(
		ctx context.Context,
		actorUserID string,
		invitation Invitation,
	) (*Invitation, error)

	GetInvitationByTokenHash(
		ctx context.Context,
		tokenHash string,
	) (*Invitation, error)

	ListInvitationsForUser(
		ctx context.Context,
		actorUserID string,
		userID string,
	) ([]Invitation, error)

	RevokeInvitation(
		ctx context.Context,
		actorUserID string,
		invitationID string,
	) (*Invitation, error)

	ActivateUser(
		ctx context.Context,
		record ActivationRecord,
	) (*User, error)

	ListUsers(
		ctx context.Context,
		actorUserID string,
		limit int,
		offset int,
	) ([]User, int, error)

	GetManagedUser(
		ctx context.Context,
		actorUserID string,
		userID string,
	) (*User, error)

	UpdateUserStatus(
		ctx context.Context,
		actorUserID string,
		targetUserID string,
		targetStatus string,
	) (*UserStatusUpdateResult, error)

	RevokeSessionsForUser(
		ctx context.Context,
		actorUserID string,
		targetUserID string,
	) (*RevokeSessionsResult, error)

	ListAuditEvents(
		ctx context.Context,
		actorUserID string,
		limit int,
		offset int,
	) ([]AuditEvent, int, error)

	UpdatePasswordAfterChange(
		ctx context.Context,
		record PasswordChangeRecord,
	) error

	RecordAudit(ctx context.Context, entry audit.Entry) error
}

func (s *Service) adminRepository() (AdminRepository, error) {
	repo, ok := s.repo.(AdminRepository)
	if !ok {
		return nil, errors.New("repository does not support account management")
	}

	return repo, nil
}

func validateUsername(username string) error {
	if username == "" || len(username) > 64 {
		return fmt.Errorf("%w: username must be 1-64 bytes", ErrInvalidUsername)
	}

	return nil
}

func (s *Service) requireAdmin(
	ctx context.Context,
	repo AdminRepository,
	actorUserID string,
) (*User, error) {
	if strings.TrimSpace(actorUserID) == "" {
		return nil, ErrAdminRequired
	}

	actor, err := repo.GetUserByID(ctx, actorUserID)
	if errors.Is(err, ErrUserNotFound) {
		return nil, ErrAdminRequired
	}
	if err != nil {
		return nil, fmt.Errorf("get acting administrator: %w", err)
	}

	if actor.Role != "ADMIN" || actor.Status != "ACTIVE" {
		return nil, ErrAdminRequired
	}

	return actor, nil
}

// CreateUser creates a PENDING USER account. The account receives credentials
// and an independent Vault only when an invitation is redeemed during activation.
func (s *Service) CreateUser(
	ctx context.Context,
	input CreateUserInput,
) (*User, error) {
	if s.repo == nil {
		return nil, errors.New("account service unavailable")
	}

	repo, err := s.adminRepository()
	if err != nil {
		return nil, err
	}

	actor, err := s.requireAdmin(ctx, repo, input.ActorUserID)
	if err != nil {
		return nil, err
	}

	username := strings.TrimSpace(input.Username)
	if err := validateUsername(username); err != nil {
		return nil, err
	}

	user := User{
		ID:       uuid.NewString(),
		Username: username,
	}

	created, err := repo.CreateManagedUser(ctx, actor.ID, user)
	if err != nil {
		return nil, err
	}

	return created, nil
}

// CreateInvitation creates one expiring, one-time invitation for a PENDING
// USER. The plaintext token is returned only here and is never persisted.
func (s *Service) CreateInvitation(
	ctx context.Context,
	input CreateInvitationInput,
) (*InvitationCreationResult, error) {
	if s.repo == nil {
		return nil, errors.New("account service unavailable")
	}

	repo, err := s.adminRepository()
	if err != nil {
		return nil, err
	}

	actor, err := s.requireAdmin(ctx, repo, input.ActorUserID)
	if err != nil {
		return nil, err
	}

	if strings.TrimSpace(input.TargetUserID) == "" {
		return nil, ErrUserNotFound
	}

	token, tokenHash, err := generateInvitationToken()
	if err != nil {
		return nil, err
	}

	invitation := Invitation{
		ID:        uuid.NewString(),
		UserID:    input.TargetUserID,
		TokenHash: tokenHash,
		CreatedBy: actor.ID,
		ExpiresAt: time.Now().UTC().Add(InvitationLifetime).Format(sqliteTimeFormat),
	}

	created, err := repo.CreateInvitation(ctx, actor.ID, invitation)
	if err != nil {
		return nil, err
	}

	return &InvitationCreationResult{
		Invitation: created,
		Token:      token,
	}, nil
}

// ListInvitationsForUser returns invitation audit metadata without token hashes.
func (s *Service) ListInvitationsForUser(
	ctx context.Context,
	actorUserID string,
	targetUserID string,
) ([]Invitation, error) {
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

	return repo.ListInvitationsForUser(ctx, actor.ID, targetUserID)
}

// RevokeInvitation revokes an outstanding invitation, preserving its record.
func (s *Service) RevokeInvitation(
	ctx context.Context,
	actorUserID string,
	invitationID string,
) (*Invitation, error) {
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

	if strings.TrimSpace(invitationID) == "" {
		return nil, ErrInvitationNotFound
	}

	return repo.RevokeInvitation(ctx, actor.ID, invitationID)
}

// ValidateInvitation verifies that a plaintext token refers to an active,
// unexpired, unredeemed, unrevoked invitation for a PENDING user.
func (s *Service) ValidateInvitation(
	ctx context.Context,
	token string,
) (*InvitationValidation, error) {
	if s.repo == nil {
		return nil, errors.New("account service unavailable")
	}

	repo, err := s.adminRepository()
	if err != nil {
		return nil, err
	}

	invitation, _, err := s.validateInvitationToken(ctx, repo, token)
	if err != nil {
		return nil, err
	}

	return &InvitationValidation{
		Valid:     true,
		ExpiresAt: invitation.ExpiresAt,
	}, nil
}

func (s *Service) validateInvitationToken(
	ctx context.Context,
	repo AdminRepository,
	token string,
) (*Invitation, *User, error) {
	if strings.TrimSpace(token) == "" {
		return nil, nil, ErrInvitationNotFound
	}

	computedHash := hashInvitationToken(token)

	invitation, err := repo.GetInvitationByTokenHash(ctx, computedHash)
	if errors.Is(err, ErrInvitationNotFound) {
		return nil, nil, ErrInvitationNotFound
	}
	if err != nil {
		return nil, nil, fmt.Errorf("get invitation: %w", err)
	}

	if subtle.ConstantTimeCompare(
		[]byte(invitation.TokenHash),
		[]byte(computedHash),
	) != 1 {
		return nil, nil, ErrInvitationNotFound
	}

	user, err := repo.GetUserByID(ctx, invitation.UserID)
	if errors.Is(err, ErrUserNotFound) {
		return nil, nil, ErrInvitationUserNotFound
	}
	if err != nil {
		return nil, nil, fmt.Errorf("get invited user: %w", err)
	}

	if err := validateInvitationState(invitation, user, time.Now().UTC()); err != nil {
		return nil, nil, err
	}

	return invitation, user, nil
}

func validateInvitationState(
	invitation *Invitation,
	user *User,
	now time.Time,
) error {
	if invitation == nil {
		return ErrInvitationNotFound
	}

	if invitation.RevokedAt != "" {
		return ErrInvitationRevoked
	}

	if invitation.RedeemedAt != "" {
		return ErrInvitationRedeemed
	}

	expiresAt, err := parseSQLiteTime(invitation.ExpiresAt)
	if err != nil || !expiresAt.After(now) {
		return ErrInvitationExpired
	}

	if user == nil {
		return ErrInvitationUserNotFound
	}

	if user.Status != "PENDING" {
		return ErrInvitationUserNotPending
	}

	return nil
}

// Activate redeems an invitation and atomically initializes the user's
// credentials, independent Vault, and ACTIVE status.
func (s *Service) Activate(
	ctx context.Context,
	input ActivationInput,
) (*ActivationResult, error) {
	if s.repo == nil {
		return nil, errors.New("account service unavailable")
	}

	repo, err := s.adminRepository()
	if err != nil {
		return nil, err
	}

	if strings.TrimSpace(input.Token) == "" ||
		len(input.Password) < 8 ||
		len(input.Password) > 1024 {
		s.recordFailedActivation(ctx, repo, nil, "invalid_input")
		return nil, ErrInvalidActivationInput
	}

	invitation, user, err := s.validateInvitationToken(
		ctx,
		repo,
		input.Token,
	)
	if err != nil {
		var targetID *string
		if user != nil {
			targetID = &user.ID
		}
		s.recordFailedActivation(ctx, repo, targetID, activationFailureReason(err))
		return nil, err
	}

	material, err := generateNewAccountMaterial(input.Password)
	if err != nil {
		return nil, fmt.Errorf("prepare account credentials: %w", err)
	}

	defer material.ClearKeys()

	activated, err := repo.ActivateUser(ctx, ActivationRecord{
		InvitationID: invitation.ID,
		TokenHash:    invitation.TokenHash,
		UserID:       user.ID,
		PasswordHash: material.PasswordHash,
		PasswordSalt: material.PasswordSalt,
		Metadata:     material.Vault,
	})
	if err != nil {
		s.recordFailedActivation(ctx, repo, &user.ID, activationFailureReason(err))
		return nil, err
	}

	return &ActivationResult{
		UserID:      activated.ID,
		Username:    activated.Username,
		Role:        activated.Role,
		Status:      activated.Status,
		CreatedAt:   activated.CreatedAt,
		RecoveryKey: material.RecoveryKey,
	}, nil
}

func (s *Service) recordFailedActivation(
	ctx context.Context,
	repo AdminRepository,
	targetUserID *string,
	reason string,
) {
	_ = repo.RecordAudit(ctx, audit.Entry{
		TargetUserID: targetUserID,
		Action:       "user.activation_failed",
		Details: map[string]any{
			"reason": reason,
		},
	})
}

func activationFailureReason(err error) string {
	switch {
	case errors.Is(err, ErrInvalidActivationInput):
		return "invalid_input"
	case errors.Is(err, ErrInvitationExpired):
		return "expired"
	case errors.Is(err, ErrInvitationRevoked):
		return "revoked"
	case errors.Is(err, ErrInvitationRedeemed):
		return "redeemed"
	case errors.Is(err, ErrInvitationUserNotFound):
		return "user_not_found"
	case errors.Is(err, ErrInvitationUserNotPending):
		return "user_not_pending"
	case errors.Is(err, ErrInvitationNotFound):
		return "not_found"
	default:
		return "unknown"
	}
}

func generateInvitationToken() (string, string, error) {
	raw, err := pescrypto.RandomBytes(InvitationTokenSize)
	if err != nil {
		return "", "", fmt.Errorf("generate invitation token: %w", err)
	}
	defer clearBytes(raw)

	token := base64.RawURLEncoding.EncodeToString(raw)
	return token, hashInvitationToken(token), nil
}

func hashInvitationToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func parseSQLiteTime(value string) (time.Time, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return time.Time{}, errors.New("empty time")
	}

	layouts := []string{
		sqliteTimeFormat,
		time.RFC3339Nano,
		time.RFC3339,
	}

	for _, layout := range layouts {
		if parsed, err := time.ParseInLocation(layout, value, time.UTC); err == nil {
			return parsed.UTC(), nil
		}
	}

	return time.Time{}, fmt.Errorf("unsupported time format: %q", value)
}
