package server

import (
	"context"
	"database/sql"
	"goledgerly/internal/accounting"
	"goledgerly/internal/auth"
	"goledgerly/internal/backup"
	"goledgerly/internal/billing"
	"goledgerly/internal/company"
	"goledgerly/internal/config"
	"goledgerly/internal/handlers"
	"goledgerly/internal/inventory"
	"goledgerly/internal/middleware"
	"goledgerly/internal/models"
	"goledgerly/internal/party"
	"goledgerly/internal/reports"
	"log/slog"
	"net/http"
	"os"
	"time"
)

// BuildRouter initializes default company/COA/admin, constructs all services and
// handlers, and returns the fully wrapped net/http handler.
func BuildRouter(ctx context.Context, conn *sql.DB, cfg config.Config, logger *slog.Logger) (http.Handler, *auth.Service, error) {
	backupMgr := backup.NewManager(conn, cfg.DBPath, cfg.BackupDir, cfg.BackupRetentionCount, logger)
	return BuildRouterWithBackup(ctx, conn, cfg, backupMgr, logger)
}

// BuildRouterWithBackup initializes the router with an explicit backup.Manager.
func BuildRouterWithBackup(ctx context.Context, conn *sql.DB, cfg config.Config, backupMgr *backup.Manager, logger *slog.Logger) (http.Handler, *auth.Service, error) {
	if logger == nil {
		logger = slog.Default()
	}

	if cfg.AuthSecret == "" {
		secret, err := auth.GenerateRandomSecret(32)
		if err != nil {
			return nil, nil, err
		}
		cfg.AuthSecret = secret
	}

	compSvc := company.NewService(conn)
	if _, err := compSvc.EnsureDefaultCompany(ctx); err != nil {
		return nil, nil, err
	}

	authSvc := auth.NewService(conn, cfg.AuthSecret, 12*time.Hour)
	genPass, created, err := authSvc.EnsureInitialAdmin(ctx, 1, os.Getenv("GOLEDGERLY_ADMIN_PASSWORD"))
	if err != nil {
		return nil, nil, err
	}
	if created && genPass != "" {
		logger.Info("initial admin user provisioned; store this generated password securely",
			"username", "admin",
			"initial_password", genPass,
		)
	}

	acctSvc := accounting.NewService(conn)
	invSvc := inventory.NewService(conn)
	partySvc := party.NewService(conn, acctSvc)
	invoiceSvc := billing.NewInvoiceService(conn, invSvc, acctSvc)
	paymentSvc := billing.NewPaymentService(conn, acctSvc)
	reportsSvc := reports.NewService(conn)

	mux := http.NewServeMux()

	// System & Auth
	sysHandler := handlers.NewSystemHandler(conn, cfg)
	sysHandler.RegisterRoutes(mux)
	mux.HandleFunc("GET /api/v1/openapi.json", serveOpenAPISpec)
	mux.HandleFunc("GET /api/v1/swagger.json", serveOpenAPISpec)

	authHandler := handlers.NewAuthHandler(authSvc)
	mux.HandleFunc("POST /api/v1/auth/login", authHandler.Login)

	allRoles := []models.UserRole{models.RoleAdmin, models.RoleManager, models.RoleCashier, models.RoleAuditor}
	writeRoles := []models.UserRole{models.RoleAdmin, models.RoleManager, models.RoleCashier}
	managerRoles := []models.UserRole{models.RoleAdmin, models.RoleManager}
	adminOnly := []models.UserRole{models.RoleAdmin}

	rbac := func(roles []models.UserRole, fn http.HandlerFunc) http.Handler {
		return middleware.RequireRoleIfLAN(cfg, roles, fn)
	}

	// Company
	compHandler := handlers.NewCompanyHandler(compSvc)
	mux.Handle("GET /api/v1/company", rbac(allRoles, compHandler.Get))
	mux.Handle("PUT /api/v1/company", rbac(adminOnly, compHandler.Update))

	// Parties
	partyHandler := handlers.NewPartyHandler(partySvc)
	mux.Handle("POST /api/v1/parties", rbac(writeRoles, partyHandler.Create))
	mux.Handle("GET /api/v1/parties", rbac(allRoles, partyHandler.List))
	mux.Handle("GET /api/v1/parties/{id}", rbac(allRoles, partyHandler.Get))
	mux.Handle("PUT /api/v1/parties/{id}", rbac(writeRoles, partyHandler.Update))

	// Items & Inventory
	itemHandler := handlers.NewItemHandler(invSvc)
	mux.Handle("POST /api/v1/items", rbac(writeRoles, itemHandler.Create))
	mux.Handle("GET /api/v1/items", rbac(allRoles, itemHandler.List))
	mux.Handle("GET /api/v1/items/{id}", rbac(allRoles, itemHandler.Get))
	mux.Handle("PUT /api/v1/items/{id}", rbac(writeRoles, itemHandler.Update))
	mux.Handle("POST /api/v1/items/{id}/adjust-stock", rbac(managerRoles, itemHandler.AdjustStock))

	// Invoices
	invHandler := handlers.NewInvoiceHandler(invoiceSvc)
	mux.Handle("POST /api/v1/invoices", rbac(writeRoles, invHandler.Create))
	mux.Handle("GET /api/v1/invoices", rbac(allRoles, invHandler.List))
	mux.Handle("GET /api/v1/invoices/{id}", rbac(allRoles, invHandler.Get))
	mux.Handle("PUT /api/v1/invoices/{id}", rbac(writeRoles, invHandler.Update))
	mux.Handle("POST /api/v1/invoices/{id}/finalize", rbac(writeRoles, invHandler.Finalize))
	mux.Handle("POST /api/v1/invoices/{id}/cancel", rbac(managerRoles, invHandler.Cancel))

	// Payments
	payHandler := handlers.NewPaymentHandler(paymentSvc)
	mux.Handle("POST /api/v1/payments", rbac(writeRoles, payHandler.Create))
	mux.Handle("GET /api/v1/payments", rbac(allRoles, payHandler.List))
	mux.Handle("GET /api/v1/payments/{id}", rbac(allRoles, payHandler.Get))

	// Reports (Phase 4)
	repHandler := handlers.NewReportsHandler(reportsSvc)
	mux.Handle("GET /api/v1/reports/dashboard", rbac(allRoles, repHandler.Dashboard))
	mux.Handle("GET /api/v1/reports/gst-summary", rbac(allRoles, repHandler.GSTSummary))
	mux.Handle("GET /api/v1/reports/party-statement/{id}", rbac(allRoles, repHandler.PartyStatement))
	mux.Handle("GET /api/v1/reports/stock-summary", rbac(allRoles, repHandler.StockSummary))

	// Backups (Phase 4)
	backupHandler := handlers.NewBackupHandler(backupMgr)
	mux.Handle("GET /api/v1/backups", rbac(managerRoles, backupHandler.List))
	mux.Handle("POST /api/v1/backups", rbac(adminOnly, backupHandler.Create))

	// Embedded React SPA fallback (never overrides /api/... routes)
	mux.Handle("/", spaFallbackHandler())

	root := middleware.Logging(
		logger,
		middleware.CORS(
			cfg.AllowedOrigins,
			cfg.AllowCredentials,
			middleware.Auth(cfg, mux),
		),
	)

	return root, authSvc, nil
}
