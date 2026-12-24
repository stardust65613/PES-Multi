package audit

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
)

// Execer is implemented by *sql.DB and *sql.Tx.
type Execer interface {
	ExecContext(
		ctx context.Context,
		query string,
		args ...any,
	) (sql.Result, error)
}

// Entry describes one security-relevant audit event.
// Details must never contain passwords, tokens, hashes, or key material.
type Entry struct {
	ActorUserID  *string
	TargetUserID *string
	Action       string
	ResourceType string
	ResourceID   string
	Details      map[string]any
}

func nullable(value *string) any {
	if value == nil || *value == "" {
		return nil
	}

	return *value
}

// Write inserts one audit event using the provided database or transaction.
// The existing audit_logs schema is used as-is.
func Write(
	ctx context.Context,
	exec Execer,
	entry Entry,
) error {
	if exec == nil {
		return fmt.Errorf("audit writer is required")
	}

	if entry.Action == "" {
		return fmt.Errorf("audit action is required")
	}

	details := make(map[string]any, len(entry.Details)+2)
	for key, value := range entry.Details {
		details[key] = value
	}

	if entry.ResourceType != "" {
		details["resource_type"] = entry.ResourceType
	}
	if entry.ResourceID != "" {
		details["resource_id"] = entry.ResourceID
	}

	encoded, err := json.Marshal(details)
	if err != nil {
		return fmt.Errorf("encode audit details: %w", err)
	}

	var legacyActor any
	if entry.ActorUserID != nil && *entry.ActorUserID != "" {
		legacyActor = *entry.ActorUserID
	}

	_, err = exec.ExecContext(ctx, `
		INSERT INTO audit_logs (
			action,
			actor,
			details_json,
			actor_user_id,
			target_user_id
		)
		VALUES (?, ?, ?, ?, ?)
	`,
		entry.Action,
		legacyActor,
		string(encoded),
		nullable(entry.ActorUserID),
		nullable(entry.TargetUserID),
	)
	if err != nil {
		return fmt.Errorf("write audit log: %w", err)
	}

	return nil
}
