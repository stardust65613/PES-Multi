package main

import (
	"context"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"pes/backend/internal/auth"
	"pes/backend/internal/config"
	"pes/backend/internal/database"
	"pes/backend/internal/file"
	"pes/backend/internal/handler"
	"pes/backend/internal/middleware"
	"pes/backend/internal/storage"
	"pes/backend/internal/vault"
)

func main() {
	// Load application configuration.
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("Configuration error: %v", err)
	}

	// Initialize database.
	db, err := database.Open(cfg.DatabasePath)
	if err != nil {
		log.Fatalf("Database connection error: %v", err)
	}
	defer db.Close()

	if err := database.Migrate(context.Background(), db); err != nil {
		log.Fatalf("Database migration error: %v", err)
	}

	log.Println("SQLite connected and migrations completed")

	// Initialize Vault Manager.
	vaultManager, err := vault.NewManager(15 * time.Minute)
	if err != nil {
		log.Fatalf("Vault manager initialization error: %v", err)
	}

	// Initialize repositories.
	authRepository := auth.NewRepository(db)
	fileRepository := file.NewRepository(db)

	// Initialize object storage.
	objectStorage, err := storage.NewFilesystem(cfg.StoragePath)
	if err != nil {
		log.Fatalf("File storage initialization error: %v", err)
	}

	// Initialize application services.
	authService := auth.NewService(authRepository, vaultManager)

	fileService := file.NewService(
		fileRepository,
		objectStorage,
		vaultManager,
	)

	// Initialize handlers.
	setupHandler := handler.NewSetupHandler(authService)
	authHandler := handler.NewAuthHandler(authService)
	activationHandler := handler.NewActivationHandler(authService)
	adminHandler := handler.NewAdminHandler(authService)
	auditHandler := handler.NewAuditHandler(authService)
	fileHandler := handler.NewFileHandler(fileService)
	managementHandler := handler.NewManagementHandler(fileService)

	// Initialize session middleware.
	sessionMiddleware := middleware.NewSessionMiddleware(
		authRepository,
		vaultManager,
		"pes_session",
	)

	// Revoke previous sessions on server startup.
	if err := authRepository.RevokeAllSessions(context.Background()); err != nil {
		log.Fatalf("Revoke previous sessions error: %v", err)
	}

	// Register HTTP routes.
	mux := http.NewServeMux()

	// Public endpoints.
	mux.HandleFunc("GET /api/health", handler.Health)
	setupHandler.RegisterRoutes(mux)

	mux.HandleFunc("POST /api/auth/login", authHandler.Login)
	mux.HandleFunc("POST /api/auth/recovery", authHandler.Recover)

	// Public invitation validation and activation endpoints.
	mux.HandleFunc(
		"POST /api/auth/invitations/validate",
		activationHandler.ValidateInvitation,
	)
	mux.HandleFunc("POST /api/auth/activate", activationHandler.Activate)

	// Admin account-management endpoints.
	mux.Handle(
		"POST /api/admin/users",
		sessionMiddleware.RequireSession(
			sessionMiddleware.RequireAdmin(
				http.HandlerFunc(adminHandler.CreateUser),
			),
		),
	)

	mux.Handle(
		"POST /api/admin/users/{userID}/invitations",
		sessionMiddleware.RequireSession(
			sessionMiddleware.RequireAdmin(
				http.HandlerFunc(adminHandler.CreateInvitation),
			),
		),
	)

	mux.Handle(
		"GET /api/admin/users/{userID}/invitations",
		sessionMiddleware.RequireSession(
			sessionMiddleware.RequireAdmin(
				http.HandlerFunc(adminHandler.ListInvitations),
			),
		),
	)

	mux.Handle(
		"POST /api/admin/invitations/{invitationID}/revoke",
		sessionMiddleware.RequireSession(
			sessionMiddleware.RequireAdmin(
				http.HandlerFunc(adminHandler.RevokeInvitation),
			),
		),
	)

	mux.Handle(
		"GET /api/admin/users",
		sessionMiddleware.RequireSession(
			sessionMiddleware.RequireAdmin(
				http.HandlerFunc(adminHandler.ListUsers),
			),
		),
	)

	mux.Handle(
		"GET /api/admin/users/{userID}",
		sessionMiddleware.RequireSession(
			sessionMiddleware.RequireAdmin(
				http.HandlerFunc(adminHandler.GetUser),
			),
		),
	)

	mux.Handle(
		"PATCH /api/admin/users/{userID}/status",
		sessionMiddleware.RequireSession(
			sessionMiddleware.RequireAdmin(
				http.HandlerFunc(adminHandler.UpdateUserStatus),
			),
		),
	)

	mux.Handle(
		"POST /api/admin/users/{userID}/revoke-sessions",
		sessionMiddleware.RequireSession(
			sessionMiddleware.RequireAdmin(
				http.HandlerFunc(adminHandler.RevokeSessions),
			),
		),
	)

	// Authenticated endpoints.
	mux.Handle(
		"POST /api/auth/logout",
		sessionMiddleware.RequireSession(
			http.HandlerFunc(authHandler.Logout),
		),
	)

	mux.Handle(
		"POST /api/auth/change-password",
		sessionMiddleware.RequireSession(
			http.HandlerFunc(authHandler.ChangePassword),
		),
	)

	mux.Handle(
		"GET /api/auth/me",
		sessionMiddleware.RequireSession(
			http.HandlerFunc(authHandler.Me),
		),
	)

	mux.Handle(
		"GET /api/audit",
		sessionMiddleware.RequireSession(
			http.HandlerFunc(auditHandler.ListAudit),
		),
	)

	// File endpoints.
	mux.Handle(
		"POST /api/files",
		sessionMiddleware.RequireSession(
			sessionMiddleware.RequireVault(
				http.HandlerFunc(fileHandler.Upload),
			),
		),
	)

	mux.Handle(
		"GET /api/files/{fileID}/download",
		sessionMiddleware.RequireSession(
			sessionMiddleware.RequireVault(
				http.HandlerFunc(fileHandler.Download),
			),
		),
	)

	mux.Handle(
		"GET /api/files/{fileID}/preview",
		sessionMiddleware.RequireSession(
			sessionMiddleware.RequireVault(
				http.HandlerFunc(fileHandler.Preview),
			),
		),
	)

	mux.Handle(
		"DELETE /api/files/{fileID}",
		sessionMiddleware.RequireSession(
			http.HandlerFunc(fileHandler.Delete),
		),
	)

	// File metadata endpoints.
	mux.Handle(
		"GET /api/files",
		sessionMiddleware.RequireSession(
			http.HandlerFunc(managementHandler.ListFiles),
		),
	)

	mux.Handle(
		"GET /api/files/{fileID}",
		sessionMiddleware.RequireSession(
			http.HandlerFunc(managementHandler.GetFileMetadata),
		),
	)

	mux.Handle(
		"PATCH /api/files/{fileID}",
		sessionMiddleware.RequireSession(
			http.HandlerFunc(managementHandler.UpdateFile),
		),
	)

	// Folder management endpoints.
	mux.Handle(
		"POST /api/folders",
		sessionMiddleware.RequireSession(
			http.HandlerFunc(managementHandler.CreateFolder),
		),
	)

	mux.Handle(
		"GET /api/folders",
		sessionMiddleware.RequireSession(
			http.HandlerFunc(managementHandler.ListFolders),
		),
	)

	mux.Handle(
		"GET /api/folders/{folderID}",
		sessionMiddleware.RequireSession(
			http.HandlerFunc(managementHandler.GetFolder),
		),
	)

	mux.Handle(
		"PATCH /api/folders/{folderID}",
		sessionMiddleware.RequireSession(
			http.HandlerFunc(managementHandler.UpdateFolder),
		),
	)

	mux.Handle(
		"DELETE /api/folders/{folderID}",
		sessionMiddleware.RequireSession(
			http.HandlerFunc(managementHandler.DeleteFolder),
		),
	)

	// Initialize CSRF protection.
	appOrigin := strings.TrimSpace(os.Getenv("PES_APP_ORIGIN"))
	if appOrigin == "" {
		log.Fatal("PES_APP_ORIGIN is required")
	}

	allowedOrigins := []string{appOrigin}
	adminOrigin := strings.TrimSpace(os.Getenv("PES_ADMIN_ORIGIN"))
	if adminOrigin == "" {
		parsedAppOrigin, parseErr := url.Parse(appOrigin)
		if parseErr == nil && parsedAppOrigin.Hostname() != "" {
			adminOrigin = parsedAppOrigin.Scheme + "://admin." + parsedAppOrigin.Host
		}
	}
	if adminOrigin != "" && adminOrigin != appOrigin {
		allowedOrigins = append(allowedOrigins, adminOrigin)
	}

	csrfMiddleware, err := middleware.NewCSRFMiddleware(allowedOrigins...)
	if err != nil {
		log.Fatalf("CSRF middleware initialization error: %v", err)
	}

	// Initialize HTTP server.
	server := &http.Server{
		Addr:              ":" + cfg.ServerPort,
		Handler:           csrfMiddleware.Protect(mux),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       15 * time.Minute,
		WriteTimeout:      15 * time.Minute,
		IdleTimeout:       60 * time.Second,
	}

	// Handle graceful shutdown.
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(stop)

	go func() {
		log.Printf("PES backend running on port %s", cfg.ServerPort)

		if err := server.ListenAndServe(); err != nil &&
			err != http.ErrServerClosed {
			log.Fatalf("Server error: %v", err)
		}
	}()

	<-stop

	log.Println("Shutting down server...")

	shutdownCtx, cancel := context.WithTimeout(
		context.Background(),
		15*time.Second,
	)
	defer cancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		log.Printf("Graceful shutdown error: %v", err)
	}
}
