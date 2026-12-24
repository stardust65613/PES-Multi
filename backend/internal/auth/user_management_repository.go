package auth

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"pes/backend/internal/audit"
)

func nullableStringPointer(value sql.NullString) *string {
	if !value.Valid {
		return nil
	}
	copyValue := value.String
	return &copyValue
}

// ListUsers returns a bounded page of accounts in a stable order.
func (r *Repository) ListUsers(
	ctx context.Context,
	actorUserID string,
	limit int,
	offset int,
) ([]User, int, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, 0, fmt.Errorf("begin list users transaction: %w", err)
	}
	defer tx.Rollback()

	if err := ensureAdminTx(ctx, tx, actorUserID); err != nil {
		return nil, 0, err
	}

	var total int
	if err := tx.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM users
	`).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count users: %w", err)
	}

	rows, err := tx.QueryContext(ctx, `
		SELECT
			id,
			username,
			password_hash,
			password_salt,
			role,
			status,
			disabled_at,
			created_at,
			updated_at
		FROM users
		ORDER BY created_at DESC, id DESC
		LIMIT ? OFFSET ?
	`, limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("list users: %w", err)
	}
	defer rows.Close()

	users := make([]User, 0)
	for rows.Next() {
		user, err := scanUser(rows)
		if err != nil {
			return nil, 0, fmt.Errorf("scan user: %w", err)
		}
		users = append(users, *user)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterate users: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return nil, 0, fmt.Errorf("commit list users transaction: %w", err)
	}

	return users, total, nil
}

// GetManagedUser returns one account after confirming the actor is an ADMIN.
func (r *Repository) GetManagedUser(
	ctx context.Context,
	actorUserID string,
	userID string,
) (*User, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin get user transaction: %w", err)
	}
	defer tx.Rollback()

	if err := ensureAdminTx(ctx, tx, actorUserID); err != nil {
		return nil, err
	}

	user, err := scanUser(tx.QueryRowContext(ctx, `
		SELECT
			id,
			username,
			password_hash,
			password_salt,
			role,
			status,
			disabled_at,
			created_at,
			updated_at
		FROM users
		WHERE id = ?
	`, userID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrUserNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get managed user: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit get user transaction: %w", err)
	}

	return user, nil
}

// UpdateUserStatus atomically disables or re-enables one USER account.
// Disabling revokes every session. Re-enabling never restores sessions.
func (r *Repository) UpdateUserStatus(
	ctx context.Context,
	actorUserID string,
	targetUserID string,
	targetStatus string,
) (*UserStatusUpdateResult, error) {
	if targetStatus != "ACTIVE" && targetStatus != "DISABLED" {
		return nil, ErrInvalidUserStatus
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin user status transaction: %w", err)
	}
	defer tx.Rollback()

	if err := ensureAdminTx(ctx, tx, actorUserID); err != nil {
		return nil, err
	}

	target, err := scanUser(tx.QueryRowContext(ctx, `
		SELECT
			id,
			username,
			password_hash,
			password_salt,
			role,
			status,
			disabled_at,
			created_at,
			updated_at
		FROM users
		WHERE id = ?
	`, targetUserID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrUserNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get status target user: %w", err)
	}

	if target.Role != "USER" {
		return nil, ErrCannotModifyAdmin
	}

	previousStatus := target.Status
	revokedSessions := 0
	auditAction := ""
	auditDetails := map[string]any{
		"previous_status": previousStatus,
	}

	switch targetStatus {
	case "DISABLED":
		if previousStatus == "DISABLED" {
			// Idempotent update: preserve disabled_at and Vault state.
			return &UserStatusUpdateResult{
				User:           target,
				PreviousStatus: previousStatus,
			}, nil
		}

		result, err := tx.ExecContext(ctx, `
			UPDATE users
			SET
				status = 'DISABLED',
				disabled_at = CURRENT_TIMESTAMP,
				updated_at = CURRENT_TIMESTAMP
			WHERE id = ?
				AND role = 'USER'
		`, targetUserID)
		if err != nil {
			return nil, fmt.Errorf("disable user: %w", err)
		}
		rows, err := result.RowsAffected()
		if err != nil {
			return nil, fmt.Errorf("check user disable: %w", err)
		}
		if rows != 1 {
			return nil, ErrInvalidStatusTransition
		}

		sessionResult, err := tx.ExecContext(ctx, `
			UPDATE sessions
			SET revoked_at = CURRENT_TIMESTAMP
			WHERE user_id = ?
				AND revoked_at IS NULL
		`, targetUserID)
		if err != nil {
			return nil, fmt.Errorf("revoke disabled user sessions: %w", err)
		}
		revoked, err := sessionResult.RowsAffected()
		if err != nil {
			return nil, fmt.Errorf("check disabled user session revocation: %w", err)
		}
		revokedSessions = int(revoked)
		auditAction = "user.disable"
		auditDetails["status"] = "DISABLED"

	case "ACTIVE":
		switch previousStatus {
		case "ACTIVE":
			// Idempotent update: return current metadata without changing
			// sessions, Vault state, or timestamps.
			return &UserStatusUpdateResult{
				User:           target,
				PreviousStatus: previousStatus,
			}, nil

		case "PENDING":
			return nil, ErrInvalidStatusTransition

		case "DISABLED":
			var vaultExists bool
			if err := tx.QueryRowContext(ctx, `
				SELECT EXISTS (
					SELECT 1 FROM vault_metadata WHERE user_id = ?
				)
			`, targetUserID).Scan(&vaultExists); err != nil {
				return nil, fmt.Errorf("check enabling user Vault: %w", err)
			}

			nextStatus := "PENDING"
			if target.PasswordHash != "" && vaultExists {
				nextStatus = "ACTIVE"
			}

			result, err := tx.ExecContext(ctx, `
				UPDATE users
				SET
					status = ?,
					disabled_at = NULL,
					updated_at = CURRENT_TIMESTAMP
				WHERE id = ?
					AND role = 'USER'
			`, nextStatus, targetUserID)
			if err != nil {
				return nil, fmt.Errorf("enable user: %w", err)
			}
			rows, err := result.RowsAffected()
			if err != nil {
				return nil, fmt.Errorf("check user enable: %w", err)
			}
			if rows != 1 {
				return nil, ErrInvalidStatusTransition
			}

			// Re-enabling must not restore any session that existed before
			// the account was disabled.
			sessionResult, err := tx.ExecContext(ctx, `
				UPDATE sessions
				SET revoked_at = CURRENT_TIMESTAMP
				WHERE user_id = ?
					AND revoked_at IS NULL
			`, targetUserID)
			if err != nil {
				return nil, fmt.Errorf("revoke sessions on user enable: %w", err)
			}
			revoked, err := sessionResult.RowsAffected()
			if err != nil {
				return nil, fmt.Errorf("check enable session revocation: %w", err)
			}
			revokedSessions = int(revoked)
			auditAction = "user.enable"
			auditDetails["status"] = nextStatus

		default:
			return nil, ErrInvalidStatusTransition
		}
	}

	updated, err := scanUser(tx.QueryRowContext(ctx, `
		SELECT
			id,
			username,
			password_hash,
			password_salt,
			role,
			status,
			disabled_at,
			created_at,
			updated_at
		FROM users
		WHERE id = ?
	`, targetUserID))
	if err != nil {
		return nil, fmt.Errorf("read updated user: %w", err)
	}

	if revokedSessions > 0 {
		auditDetails["revoked_sessions"] = revokedSessions
	}

	err = audit.Write(ctx, tx, audit.Entry{
		ActorUserID:  &actorUserID,
		TargetUserID: &targetUserID,
		Action:       auditAction,
		ResourceType: "user",
		ResourceID:   targetUserID,
		Details:      auditDetails,
	})
	if err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit user status transaction: %w", err)
	}

	return &UserStatusUpdateResult{
		User:            updated,
		PreviousStatus:  previousStatus,
		RevokedSessions: revokedSessions,
	}, nil
}

// RevokeSessionsForUser revokes every unrevoked session belonging to one USER.
func (r *Repository) RevokeSessionsForUser(
	ctx context.Context,
	actorUserID string,
	targetUserID string,
) (*RevokeSessionsResult, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin revoke sessions transaction: %w", err)
	}
	defer tx.Rollback()

	if err := ensureAdminTx(ctx, tx, actorUserID); err != nil {
		return nil, err
	}

	target, err := scanUser(tx.QueryRowContext(ctx, `
		SELECT
			id,
			username,
			password_hash,
			password_salt,
			role,
			status,
			disabled_at,
			created_at,
			updated_at
		FROM users
		WHERE id = ?
	`, targetUserID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrUserNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get session revocation target: %w", err)
	}
	if target.Role != "USER" {
		return nil, ErrCannotModifyAdmin
	}

	result, err := tx.ExecContext(ctx, `
		UPDATE sessions
		SET revoked_at = CURRENT_TIMESTAMP
		WHERE user_id = ?
			AND revoked_at IS NULL
	`, targetUserID)
	if err != nil {
		return nil, fmt.Errorf("revoke user sessions: %w", err)
	}

	revoked, err := result.RowsAffected()
	if err != nil {
		return nil, fmt.Errorf("check user session revocation: %w", err)
	}

	err = audit.Write(ctx, tx, audit.Entry{
		ActorUserID:  &actorUserID,
		TargetUserID: &targetUserID,
		Action:       "session.revoke_all",
		ResourceType: "user",
		ResourceID:   targetUserID,
		Details: map[string]any{
			"revoked_sessions": revoked,
		},
	})
	if err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit revoke sessions transaction: %w", err)
	}

	return &RevokeSessionsResult{
		UserID:          targetUserID,
		RevokedSessions: int(revoked),
	}, nil
}

// allowedAuditDetailKeys is a strict allowlist for safe operational context.
// Any other key (for example filenames, paths, ciphertext, tokens, or request
// bodies) is dropped before audit metadata can be returned by the API.
var allowedAuditDetailKeys = map[string]struct{}{
	"status":           {},
	"previous_status":  {},
	"revoked_sessions": {},
	"reason":           {},
	"role":             {},
	"username":         {},
	"expires_at":       {},
}

func sanitizeAuditDetailValue(value any) (any, bool) {
	switch typed := value.(type) {
	case string:
		if len(typed) > 256 {
			return typed[:256], true
		}
		return typed, true
	case float64:
		return typed, true
	case bool:
		return typed, true
	default:
		return nil, false
	}
}

func parseAuditDetails(raw string) (map[string]any, string, string) {
	details := make(map[string]any)

	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return details, "", ""
	}

	decoded := make(map[string]any)
	if err := json.Unmarshal([]byte(trimmed), &decoded); err != nil || decoded == nil {
		return details, "", ""
	}

	resourceType, _ := decoded["resource_type"].(string)
	resourceID, _ := decoded["resource_id"].(string)
	if len(resourceType) > 128 {
		resourceType = resourceType[:128]
	}
	if len(resourceID) > 256 {
		resourceID = resourceID[:256]
	}

	for key, value := range decoded {
		if _, allowed := allowedAuditDetailKeys[key]; !allowed {
			continue
		}
		if sanitized, ok := sanitizeAuditDetailValue(value); ok {
			details[key] = sanitized
		}
	}

	return details, resourceType, resourceID
}

// ListAuditEvents returns a bounded page of safe audit metadata.
// ADMIN actors see every event; USER actors see only events where they are
// recorded as the actor or the target.
func (r *Repository) ListAuditEvents(
	ctx context.Context,
	actorUserID string,
	limit int,
	offset int,
) ([]AuditEvent, int, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, 0, fmt.Errorf("begin list audit transaction: %w", err)
	}
	defer tx.Rollback()

	var role string
	var status string
	err = tx.QueryRowContext(ctx, `
		SELECT role, status
		FROM users
		WHERE id = ?
	`, actorUserID).Scan(&role, &status)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, 0, ErrUserNotActive
	}
	if err != nil {
		return nil, 0, fmt.Errorf("check audit actor: %w", err)
	}
	if status != "ACTIVE" {
		return nil, 0, ErrUserNotActive
	}

	whereClause := ""
	filterArgs := make([]any, 0, 2)
	switch role {
	case "ADMIN":
		// ADMIN can view all permitted audit metadata.
	case "USER":
		whereClause = " WHERE actor_user_id = ? OR target_user_id = ?"
		filterArgs = append(filterArgs, actorUserID, actorUserID)
	default:
		return nil, 0, ErrAdminRequired
	}

	var total int
	countQuery := "SELECT COUNT(*) FROM audit_logs" + whereClause
	if err := tx.QueryRowContext(ctx, countQuery, filterArgs...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count audit logs: %w", err)
	}

	listQuery := `
		SELECT
			id,
			action,
			actor_user_id,
			target_user_id,
			details_json,
			created_at
		FROM audit_logs` + whereClause + `
		ORDER BY created_at DESC, id DESC
		LIMIT ? OFFSET ?`

	queryArgs := append([]any{}, filterArgs...)
	queryArgs = append(queryArgs, limit, offset)

	rows, err := tx.QueryContext(ctx, listQuery, queryArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("list audit logs: %w", err)
	}
	defer rows.Close()

	events := make([]AuditEvent, 0)
	for rows.Next() {
		var event AuditEvent
		var actorUserIDValue sql.NullString
		var targetUserIDValue sql.NullString
		var detailsJSON sql.NullString

		if err := rows.Scan(
			&event.ID,
			&event.Action,
			&actorUserIDValue,
			&targetUserIDValue,
			&detailsJSON,
			&event.CreatedAt,
		); err != nil {
			return nil, 0, fmt.Errorf("scan audit log: %w", err)
		}

		event.ActorUserID = nullableStringPointer(actorUserIDValue)
		event.TargetUserID = nullableStringPointer(targetUserIDValue)
		event.Details, event.ResourceType, event.ResourceID =
			parseAuditDetails(detailsJSON.String)
		events = append(events, event)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterate audit logs: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return nil, 0, fmt.Errorf("commit list audit transaction: %w", err)
	}

	return events, total, nil
}
