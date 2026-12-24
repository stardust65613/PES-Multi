package audit

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

type captureExecer struct {
	query string
	args  []any
	err   error
}

func (c *captureExecer) ExecContext(
	ctx context.Context,
	query string,
	args ...any,
) (sql.Result, error) {
	c.query = query
	c.args = append([]any(nil), args...)
	if c.err != nil {
		return nil, c.err
	}
	return testSQLResult{}, nil
}

// testSQLResult is the minimal sql.Result implementation needed by tests.
type testSQLResult struct{}

func (testSQLResult) LastInsertId() (int64, error) { return 0, nil }
func (testSQLResult) RowsAffected() (int64, error) { return 1, nil }

func TestWriteRejectsMissingDependencies(t *testing.T) {
	if err := Write(context.Background(), nil, Entry{Action: "x"}); err == nil {
		t.Fatal("expected error for nil execer")
	}
	if err := Write(context.Background(), &captureExecer{}, Entry{}); err == nil {
		t.Fatal("expected error for missing action")
	}
}

func TestWriteEncodesAuditEntryWithoutMutatingCallerDetails(t *testing.T) {
	exec := &captureExecer{}
	actor := "admin-1"
	target := "user-1"
	details := map[string]any{"reason": "expired"}

	err := Write(context.Background(), exec, Entry{
		ActorUserID:  &actor,
		TargetUserID: &target,
		Action:       "invitation.redeem",
		ResourceType: "invitation",
		ResourceID:   "invite-1",
		Details:      details,
	})
	if err != nil {
		t.Fatalf("Write() error = %v", err)
	}

	if _, exists := details["resource_type"]; exists {
		t.Fatal("Write() mutated caller details map")
	}
	if len(exec.args) != 5 {
		t.Fatalf("insert args = %d, want 5", len(exec.args))
	}
	if exec.args[0] != "invitation.redeem" || exec.args[1] != "admin-1" {
		t.Fatalf("unexpected action/actor args: %#v %#v", exec.args[0], exec.args[1])
	}
	if exec.args[3] != "admin-1" || exec.args[4] != "user-1" {
		t.Fatalf("unexpected actor/target user IDs: %#v %#v", exec.args[3], exec.args[4])
	}

	encoded, ok := exec.args[2].(string)
	if !ok {
		t.Fatalf("details_json = %#v, want string", exec.args[2])
	}
	var decoded map[string]any
	if err := json.Unmarshal([]byte(encoded), &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded["reason"] != "expired" ||
		decoded["resource_type"] != "invitation" ||
		decoded["resource_id"] != "invite-1" {
		t.Fatalf("decoded details = %#v", decoded)
	}
}

func TestWriteUsesNullForMissingActorAndTarget(t *testing.T) {
	exec := &captureExecer{}
	if err := Write(context.Background(), exec, Entry{
		Action: "user.activation_failed",
	}); err != nil {
		t.Fatal(err)
	}
	if exec.args[1] != nil || exec.args[3] != nil || exec.args[4] != nil {
		t.Fatalf("missing actor/target must be NULL, got %#v", exec.args)
	}
}

func TestWritePropagatesEncodingAndDatabaseErrors(t *testing.T) {
	exec := &captureExecer{err: errors.New("database failed")}
	err := Write(context.Background(), exec, Entry{Action: "test"})
	if err == nil || !strings.Contains(err.Error(), "database failed") {
		t.Fatalf("Write() error = %v, want wrapped database error", err)
	}

	err = Write(context.Background(), &captureExecer{}, Entry{
		Action:  "test",
		Details: map[string]any{"bad": func() {}},
	})
	if err == nil || !strings.Contains(err.Error(), "encode audit details") {
		t.Fatalf("Write() error = %v, want encode error", err)
	}
}
