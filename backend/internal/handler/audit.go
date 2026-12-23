package handler

import (
	"context"
	"errors"
	"net/http"

	"pes/backend/internal/auth"
	"pes/backend/internal/middleware"
)

type AuditService interface {
	ListAuditEvents(
		ctx context.Context,
		actorUserID string,
		limit int,
		offset int,
	) (*auth.AuditPage, error)
}

type AuditHandler struct {
	service AuditService
}

func NewAuditHandler(service AuditService) *AuditHandler {
	return &AuditHandler{service: service}
}

type auditEventResponse struct {
	ID           int64          `json:"id"`
	Action       string         `json:"action"`
	ActorUserID  *string        `json:"actor_user_id"`
	TargetUserID *string        `json:"target_user_id"`
	ResourceType string         `json:"resource_type"`
	ResourceID   string         `json:"resource_id"`
	Details      map[string]any `json:"details"`
	CreatedAt    string         `json:"created_at"`
}

type auditListResponse struct {
	Events []auditEventResponse `json:"events"`
	Limit  int                  `json:"limit"`
	Offset int                  `json:"offset"`
	Total  int                  `json:"total"`
}

func (h *AuditHandler) ListAudit(w http.ResponseWriter, r *http.Request) {
	actor, ok := middleware.UserFromContext(r.Context())
	if !ok || actor == nil || actor.ID == "" {
		writeLifecycleJSON(w, http.StatusUnauthorized, errorResponse{
			Error: "unauthorized",
		})
		return
	}

	if h.service == nil {
		writeLifecycleJSON(w, http.StatusInternalServerError, errorResponse{
			Error: "unable to list audit events",
		})
		return
	}

	limit, offset, err := parseBoundedPagination(
		r,
		auth.DefaultAuditPageLimit,
		auth.MaxAuditPageLimit,
	)
	if err != nil {
		writeLifecycleError(w, err)
		return
	}

	page, err := h.service.ListAuditEvents(
		r.Context(),
		actor.ID,
		limit,
		offset,
	)
	if err != nil {
		switch {
		case errors.Is(err, auth.ErrInvalidPagination):
			writeLifecycleJSON(w, http.StatusBadRequest, errorResponse{
				Error: "invalid pagination",
			})
		case errors.Is(err, auth.ErrUserNotActive):
			writeLifecycleJSON(w, http.StatusUnauthorized, errorResponse{
				Error: "unauthorized",
			})
		case errors.Is(err, auth.ErrAdminRequired):
			writeLifecycleJSON(w, http.StatusForbidden, errorResponse{
				Error: "forbidden",
			})
		default:
			writeLifecycleJSON(w, http.StatusInternalServerError, errorResponse{
				Error: "unable to list audit events",
			})
		}
		return
	}

	response := auditListResponse{
		Events: make([]auditEventResponse, 0, len(page.Events)),
		Limit:  page.Limit,
		Offset: page.Offset,
		Total:  page.Total,
	}
	for i := range page.Events {
		event := &page.Events[i]
		details := event.Details
		if details == nil {
			details = map[string]any{}
		}
		response.Events = append(response.Events, auditEventResponse{
			ID:           event.ID,
			Action:       event.Action,
			ActorUserID:  event.ActorUserID,
			TargetUserID: event.TargetUserID,
			ResourceType: event.ResourceType,
			ResourceID:   event.ResourceID,
			Details:      details,
			CreatedAt:    event.CreatedAt,
		})
	}

	writeLifecycleJSON(w, http.StatusOK, response)
}
