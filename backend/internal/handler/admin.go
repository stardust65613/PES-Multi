package handler

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"pes/backend/internal/auth"
	"pes/backend/internal/middleware"
)

type AdminService interface {
	CreateUser(
		ctx context.Context,
		input auth.CreateUserInput,
	) (*auth.User, error)

	CreateInvitation(
		ctx context.Context,
		input auth.CreateInvitationInput,
	) (*auth.InvitationCreationResult, error)

	ListInvitationsForUser(
		ctx context.Context,
		actorUserID string,
		targetUserID string,
	) ([]auth.Invitation, error)

	RevokeInvitation(
		ctx context.Context,
		actorUserID string,
		invitationID string,
	) (*auth.Invitation, error)

	ListUsers(
		ctx context.Context,
		actorUserID string,
		limit int,
		offset int,
	) (*auth.UserPage, error)

	GetManagedUser(
		ctx context.Context,
		actorUserID string,
		targetUserID string,
	) (*auth.User, error)

	UpdateUserStatus(
		ctx context.Context,
		actorUserID string,
		targetUserID string,
		targetStatus string,
	) (*auth.UserStatusUpdateResult, error)

	RevokeUserSessions(
		ctx context.Context,
		actorUserID string,
		targetUserID string,
	) (*auth.RevokeSessionsResult, error)
}

type AdminHandler struct {
	service AdminService
}

func NewAdminHandler(service AdminService) *AdminHandler {
	return &AdminHandler{service: service}
}

type adminUserResponse struct {
	ID         string  `json:"id"`
	Username   string  `json:"username"`
	Role       string  `json:"role"`
	Status     string  `json:"status"`
	DisabledAt *string `json:"disabled_at"`
	CreatedAt  string  `json:"created_at"`
	UpdatedAt  string  `json:"updated_at"`
}

type adminUserListResponse struct {
	Users  []adminUserResponse `json:"users"`
	Limit  int                 `json:"limit"`
	Offset int                 `json:"offset"`
	Total  int                 `json:"total"`
}

type adminUserStatusResponse struct {
	adminUserResponse
	RevokedSessions int `json:"revoked_sessions"`
}

type revokeSessionsResponse struct {
	UserID          string `json:"user_id"`
	RevokedSessions int    `json:"revoked_sessions"`
}

func toAdminUserResponse(user *auth.User) adminUserResponse {
	var disabledAt *string
	if user.DisabledAt.Valid {
		value := user.DisabledAt.String
		disabledAt = &value
	}

	return adminUserResponse{
		ID:         user.ID,
		Username:   user.Username,
		Role:       user.Role,
		Status:     user.Status,
		DisabledAt: disabledAt,
		CreatedAt:  user.CreatedAt,
		UpdatedAt:  user.UpdatedAt,
	}
}

func parseBoundedPagination(
	r *http.Request,
	defaultLimit int,
	maxLimit int,
) (int, int, error) {
	limit := defaultLimit
	if raw := r.URL.Query().Get("limit"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 || parsed > maxLimit {
			return 0, 0, auth.ErrInvalidPagination
		}
		limit = parsed
	}

	offset := 0
	if raw := r.URL.Query().Get("offset"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 0 {
			return 0, 0, auth.ErrInvalidPagination
		}
		offset = parsed
	}

	return limit, offset, nil
}

type invitationResponse struct {
	ID         string  `json:"id"`
	UserID     string  `json:"user_id"`
	CreatedBy  string  `json:"created_by"`
	ExpiresAt  string  `json:"expires_at"`
	RedeemedAt *string `json:"redeemed_at"`
	RevokedAt  *string `json:"revoked_at"`
	CreatedAt  string  `json:"created_at"`
}

type invitationCreationResponse struct {
	invitationResponse
	Token string `json:"token"`
}

func nullableStringPointer(value string) *string {
	if value == "" {
		return nil
	}
	copyValue := value
	return &copyValue
}

func toInvitationResponse(invitation *auth.Invitation) invitationResponse {
	return invitationResponse{
		ID:         invitation.ID,
		UserID:     invitation.UserID,
		CreatedBy:  invitation.CreatedBy,
		ExpiresAt:  invitation.ExpiresAt,
		RedeemedAt: nullableStringPointer(invitation.RedeemedAt),
		RevokedAt:  nullableStringPointer(invitation.RevokedAt),
		CreatedAt:  invitation.CreatedAt,
	}
}

func writeLifecycleJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, status, payload)
}

func (h *AdminHandler) CreateUser(w http.ResponseWriter, r *http.Request) {
	actor, ok := middleware.UserFromContext(r.Context())
	if !ok || actor == nil || actor.ID == "" {
		writeLifecycleJSON(w, http.StatusUnauthorized, errorResponse{
			Error: "unauthorized",
		})
		return
	}

	var body struct {
		Username string `json:"username"`
	}

	if err := decodeJSON(w, r, &body); err != nil {
		writeLifecycleJSON(w, http.StatusBadRequest, errorResponse{
			Error: "invalid request",
		})
		return
	}

	user, err := h.service.CreateUser(r.Context(), auth.CreateUserInput{
		ActorUserID: actor.ID,
		Username:    body.Username,
	})
	if err != nil {
		writeLifecycleError(w, err)
		return
	}

	writeLifecycleJSON(w, http.StatusCreated, toAdminUserResponse(user))
}

func (h *AdminHandler) ListUsers(w http.ResponseWriter, r *http.Request) {
	actor, ok := middleware.UserFromContext(r.Context())
	if !ok || actor == nil || actor.ID == "" {
		writeLifecycleJSON(w, http.StatusUnauthorized, errorResponse{
			Error: "unauthorized",
		})
		return
	}

	limit, offset, err := parseBoundedPagination(
		r,
		auth.DefaultUsersPageLimit,
		auth.MaxUsersPageLimit,
	)
	if err != nil {
		writeLifecycleError(w, err)
		return
	}

	page, err := h.service.ListUsers(
		r.Context(),
		actor.ID,
		limit,
		offset,
	)
	if err != nil {
		writeLifecycleError(w, err)
		return
	}

	response := adminUserListResponse{
		Users:  make([]adminUserResponse, 0, len(page.Users)),
		Limit:  page.Limit,
		Offset: page.Offset,
		Total:  page.Total,
	}
	for i := range page.Users {
		response.Users = append(
			response.Users,
			toAdminUserResponse(&page.Users[i]),
		)
	}

	writeLifecycleJSON(w, http.StatusOK, response)
}

func (h *AdminHandler) GetUser(w http.ResponseWriter, r *http.Request) {
	actor, ok := middleware.UserFromContext(r.Context())
	if !ok || actor == nil || actor.ID == "" {
		writeLifecycleJSON(w, http.StatusUnauthorized, errorResponse{
			Error: "unauthorized",
		})
		return
	}

	targetUserID := r.PathValue("userID")
	if targetUserID == "" {
		writeLifecycleJSON(w, http.StatusBadRequest, errorResponse{
			Error: "user_id is required",
		})
		return
	}

	user, err := h.service.GetManagedUser(
		r.Context(),
		actor.ID,
		targetUserID,
	)
	if err != nil {
		writeLifecycleError(w, err)
		return
	}

	writeLifecycleJSON(w, http.StatusOK, toAdminUserResponse(user))
}

func (h *AdminHandler) UpdateUserStatus(
	w http.ResponseWriter,
	r *http.Request,
) {
	actor, ok := middleware.UserFromContext(r.Context())
	if !ok || actor == nil || actor.ID == "" {
		writeLifecycleJSON(w, http.StatusUnauthorized, errorResponse{
			Error: "unauthorized",
		})
		return
	}

	targetUserID := r.PathValue("userID")
	if targetUserID == "" {
		writeLifecycleJSON(w, http.StatusBadRequest, errorResponse{
			Error: "user_id is required",
		})
		return
	}

	var body struct {
		Status string `json:"status"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		writeLifecycleJSON(w, http.StatusBadRequest, errorResponse{
			Error: "invalid request",
		})
		return
	}

	result, err := h.service.UpdateUserStatus(
		r.Context(),
		actor.ID,
		targetUserID,
		body.Status,
	)
	if err != nil {
		writeLifecycleError(w, err)
		return
	}

	writeLifecycleJSON(w, http.StatusOK, adminUserStatusResponse{
		adminUserResponse: toAdminUserResponse(result.User),
		RevokedSessions:   result.RevokedSessions,
	})
}

func (h *AdminHandler) RevokeSessions(w http.ResponseWriter, r *http.Request) {
	actor, ok := middleware.UserFromContext(r.Context())
	if !ok || actor == nil || actor.ID == "" {
		writeLifecycleJSON(w, http.StatusUnauthorized, errorResponse{
			Error: "unauthorized",
		})
		return
	}

	targetUserID := r.PathValue("userID")
	if targetUserID == "" {
		writeLifecycleJSON(w, http.StatusBadRequest, errorResponse{
			Error: "user_id is required",
		})
		return
	}

	if r.Body != nil && r.ContentLength != 0 {
		var body struct{}
		if err := decodeJSON(w, r, &body); err != nil {
			writeLifecycleJSON(w, http.StatusBadRequest, errorResponse{
				Error: "invalid request",
			})
			return
		}
	}

	result, err := h.service.RevokeUserSessions(
		r.Context(),
		actor.ID,
		targetUserID,
	)
	if err != nil {
		writeLifecycleError(w, err)
		return
	}

	writeLifecycleJSON(w, http.StatusOK, revokeSessionsResponse{
		UserID:          result.UserID,
		RevokedSessions: result.RevokedSessions,
	})
}

func (h *AdminHandler) CreateInvitation(w http.ResponseWriter, r *http.Request) {
	actor, ok := middleware.UserFromContext(r.Context())
	if !ok || actor == nil || actor.ID == "" {
		writeLifecycleJSON(w, http.StatusUnauthorized, errorResponse{
			Error: "unauthorized",
		})
		return
	}

	targetUserID := r.PathValue("userID")
	if targetUserID == "" {
		writeLifecycleJSON(w, http.StatusBadRequest, errorResponse{
			Error: "user_id is required",
		})
		return
	}

	if r.Body != nil && r.ContentLength != 0 {
		var body struct{}
		if err := decodeJSON(w, r, &body); err != nil {
			writeLifecycleJSON(w, http.StatusBadRequest, errorResponse{
				Error: "invalid request",
			})
			return
		}
	}

	result, err := h.service.CreateInvitation(
		r.Context(),
		auth.CreateInvitationInput{
			ActorUserID:  actor.ID,
			TargetUserID: targetUserID,
		},
	)
	if err != nil {
		writeLifecycleError(w, err)
		return
	}

	response := invitationCreationResponse{
		invitationResponse: toInvitationResponse(result.Invitation),
		Token:              result.Token,
	}

	writeLifecycleJSON(w, http.StatusCreated, response)
}

func (h *AdminHandler) ListInvitations(w http.ResponseWriter, r *http.Request) {
	actor, ok := middleware.UserFromContext(r.Context())
	if !ok || actor == nil || actor.ID == "" {
		writeLifecycleJSON(w, http.StatusUnauthorized, errorResponse{
			Error: "unauthorized",
		})
		return
	}

	targetUserID := r.PathValue("userID")
	if targetUserID == "" {
		writeLifecycleJSON(w, http.StatusBadRequest, errorResponse{
			Error: "user_id is required",
		})
		return
	}

	invitations, err := h.service.ListInvitationsForUser(
		r.Context(),
		actor.ID,
		targetUserID,
	)
	if err != nil {
		writeLifecycleError(w, err)
		return
	}

	response := make([]invitationResponse, 0, len(invitations))
	for i := range invitations {
		response = append(response, toInvitationResponse(&invitations[i]))
	}

	writeLifecycleJSON(w, http.StatusOK, response)
}

func (h *AdminHandler) RevokeInvitation(w http.ResponseWriter, r *http.Request) {
	actor, ok := middleware.UserFromContext(r.Context())
	if !ok || actor == nil || actor.ID == "" {
		writeLifecycleJSON(w, http.StatusUnauthorized, errorResponse{
			Error: "unauthorized",
		})
		return
	}

	invitationID := r.PathValue("invitationID")
	if invitationID == "" {
		writeLifecycleJSON(w, http.StatusBadRequest, errorResponse{
			Error: "invitation_id is required",
		})
		return
	}

	invitation, err := h.service.RevokeInvitation(
		r.Context(),
		actor.ID,
		invitationID,
	)
	if err != nil {
		writeLifecycleError(w, err)
		return
	}

	writeLifecycleJSON(w, http.StatusOK, toInvitationResponse(invitation))
}

func writeLifecycleError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, auth.ErrAdminRequired):
		writeLifecycleJSON(w, http.StatusForbidden, errorResponse{
			Error: "forbidden",
		})
	case errors.Is(err, auth.ErrInvalidPagination):
		writeLifecycleJSON(w, http.StatusBadRequest, errorResponse{
			Error: "invalid pagination",
		})
	case errors.Is(err, auth.ErrInvalidUserStatus):
		writeLifecycleJSON(w, http.StatusBadRequest, errorResponse{
			Error: "invalid account status",
		})
	case errors.Is(err, auth.ErrInvalidStatusTransition):
		writeLifecycleJSON(w, http.StatusConflict, errorResponse{
			Error: "invalid account status transition",
		})
	case errors.Is(err, auth.ErrCannotModifyAdmin):
		writeLifecycleJSON(w, http.StatusForbidden, errorResponse{
			Error: "administrator account cannot be modified",
		})
	case errors.Is(err, auth.ErrInvalidUsername):
		writeLifecycleJSON(w, http.StatusBadRequest, errorResponse{
			Error: "invalid username",
		})
	case errors.Is(err, auth.ErrUsernameTaken):
		writeLifecycleJSON(w, http.StatusConflict, errorResponse{
			Error: "username already exists",
		})
	case errors.Is(err, auth.ErrUserNotFound):
		writeLifecycleJSON(w, http.StatusNotFound, errorResponse{
			Error: "user not found",
		})
	case errors.Is(err, auth.ErrInvitationExists):
		writeLifecycleJSON(w, http.StatusConflict, errorResponse{
			Error: "an outstanding invitation already exists for this user",
		})
	case errors.Is(err, auth.ErrTargetUserNotPending):
		writeLifecycleJSON(w, http.StatusConflict, errorResponse{
			Error: "user is not pending activation",
		})
	case errors.Is(err, auth.ErrInvitationNotOutstanding):
		writeLifecycleJSON(w, http.StatusConflict, errorResponse{
			Error: "invitation is not outstanding",
		})
	case errors.Is(err, auth.ErrInvitationNotFound):
		writeLifecycleJSON(w, http.StatusNotFound, errorResponse{
			Error: "invitation not found",
		})
	case errors.Is(err, auth.ErrInvalidInvitation):
		writeLifecycleJSON(w, http.StatusBadRequest, errorResponse{
			Error: "invalid invitation",
		})
	case errors.Is(err, auth.ErrInvalidActivationInput):
		writeLifecycleJSON(w, http.StatusBadRequest, errorResponse{
			Error: "invalid activation request",
		})
	default:
		writeLifecycleJSON(w, http.StatusInternalServerError, errorResponse{
			Error: "account operation failed",
		})
	}
}
