
```Go
// Chỉ yêu cầu đăng nhập.
mux.Handle(
    "GET /api/auth/me",
    sessionMiddleware.RequireSession(
        http.HandlerFunc(authHandler.Me),
    ),
)

// Yêu cầu đăng nhập VÀ Vault đang mở.
mux.Handle(
    "GET /api/files",
    sessionMiddleware.RequireSession(
        sessionMiddleware.RequireVault(
            http.HandlerFunc(fileHandler.List),
        ),
    ),
)
```