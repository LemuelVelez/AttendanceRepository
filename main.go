package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"attendance-repository/config"
	"attendance-repository/controller"
	"attendance-repository/database"
	postgresstore "attendance-repository/database/postgres"
	redisstore "attendance-repository/database/redis"
	"attendance-repository/middleware"
	"attendance-repository/model"
	"attendance-repository/service"
	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"
	"golang.org/x/crypto/bcrypt"
)

func main() {
	_ = godotenv.Load()
	cfg := config.Load()
	if cfg.ScannerSyncKey == "" {
		log.Print("SCANNER_SYNC_KEY is empty: scanner sync endpoints will return 503")
	}

	postgresStore := postgresstore.New(cfg.PostgresDatabaseURL)
	defer func() { _ = postgresStore.Close() }()

	if len(os.Args) > 1 && os.Args[1] == "migrate" {
		if err := runMigrationCommand(postgresStore); err != nil {
			_ = postgresStore.Close()
			os.Exit(1)
		}
		return
	}

	redisStore := redisstore.New(cfg.RedisDatabaseURL)
	defer func() { _ = redisStore.Close() }()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	if err := postgresStore.Ping(ctx); err != nil {
		cancel()
		log.Fatalf("postgres unavailable: %v", err)
	}
	cancel()

	ctx, cancel = context.WithTimeout(context.Background(), 5*time.Second)
	if err := redisStore.Ping(ctx); err != nil {
		cancel()
		log.Fatalf("redis unavailable: %v", err)
	}
	cancel()

	ctx, cancel = context.WithTimeout(context.Background(), 30*time.Second)
	if err := postgresStore.Migrate(ctx); err != nil {
		cancel()
		log.Fatalf("postgres migration failed: %v", err)
	}
	cancel()

	ctx, cancel = context.WithTimeout(context.Background(), 10*time.Second)
	if err := ensureAdmin(ctx, postgresStore, cfg.AdminEmail, cfg.AdminPassword, cfg.Location); err != nil {
		cancel()
		log.Fatal(err)
	}
	cancel()

	router := buildRouter(cfg, postgresStore, redisStore)
	server := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           router,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       90 * time.Second,
	}

	go func() {
		log.Printf("attendance repository listening on http://localhost:%s", cfg.Port)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatal(err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop

	ctx, cancel = context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := server.Shutdown(ctx); err != nil {
		log.Printf("server shutdown failed: %v", err)
	}
}

const (
	ansiReset  = "\033[0m"
	ansiBold   = "\033[1m"
	ansiDim    = "\033[2m"
	ansiRed    = "\033[31m"
	ansiGreen  = "\033[32m"
	ansiYellow = "\033[33m"
	ansiCyan   = "\033[36m"
)

func terminalStyle(code, value string) string {
	if os.Getenv("NO_COLOR") != "" {
		return value
	}
	return code + value + ansiReset
}

func runMigrationCommand(postgresStore *postgresstore.Store) error {
	fmt.Println()
	fmt.Println(terminalStyle(ansiBold+ansiCyan, "╭──────────────────────────────────────────────╮"))
	fmt.Println(terminalStyle(ansiBold+ansiCyan, "│       🚀 Attendance Repository Migration     │"))
	fmt.Println(terminalStyle(ansiBold+ansiCyan, "╰──────────────────────────────────────────────╯"))
	fmt.Println()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	fmt.Printf("%s %s\n", terminalStyle(ansiBold+ansiCyan, "[1/4]"), "⚙️  Initializing migration context")
	fmt.Printf("      %s\n\n", terminalStyle(ansiGreen, "✅ Migration context ready (30s timeout)"))

	fmt.Printf("%s %s\n", terminalStyle(ansiBold+ansiCyan, "[2/4]"), "🔌 Connecting to PostgreSQL")
	if err := postgresStore.Ping(ctx); err != nil {
		fmt.Printf("      %s\n", terminalStyle(ansiRed, "❌ PostgreSQL connection failed"))
		fmt.Printf("      %s %v\n", terminalStyle(ansiRed, "↳ Error:"), err)
		return err
	}
	fmt.Printf("      %s\n\n", terminalStyle(ansiGreen, "✅ PostgreSQL connection established"))

	fmt.Printf("%s %s\n", terminalStyle(ansiBold+ansiCyan, "[3/4]"), "🧭 Checking and applying schema migrations")
	startedAt := time.Now()
	err := postgresStore.MigrateWithProgress(ctx, func(progress postgresstore.MigrationProgress) {
		if !progress.Done {
			fmt.Printf("      %s %s %s\n",
				terminalStyle(ansiYellow, "⏳"),
				terminalStyle(ansiCyan, fmt.Sprintf("[%02d/%02d]", progress.Current, progress.Total)),
				progress.Message,
			)
			return
		}

		detail := strings.TrimSpace(progress.Detail)
		if detail == "" {
			detail = "completed"
		}
		fmt.Printf("         %s %s\n",
			terminalStyle(ansiGreen, "✅"),
			terminalStyle(ansiDim, detail),
		)
	})
	if err != nil {
		fmt.Printf("      %s\n", terminalStyle(ansiRed, "❌ Schema migration failed"))
		fmt.Printf("      %s %v\n", terminalStyle(ansiRed, "↳ Error:"), err)
		return err
	}
	fmt.Printf("      %s\n", terminalStyle(ansiGreen, fmt.Sprintf("✅ All schema steps completed in %s", time.Since(startedAt).Round(time.Millisecond))))
	fmt.Println()

	fmt.Printf("%s %s\n", terminalStyle(ansiBold+ansiCyan, "[4/4]"), "🔎 Verifying database after migration")
	if err := postgresStore.Ping(ctx); err != nil {
		fmt.Printf("      %s\n", terminalStyle(ansiRed, "❌ Post-migration verification failed"))
		fmt.Printf("      %s %v\n", terminalStyle(ansiRed, "↳ Error:"), err)
		return err
	}
	fmt.Printf("      %s\n\n", terminalStyle(ansiGreen, "✅ Database is reachable and schema migration finished cleanly"))

	fmt.Println(terminalStyle(ansiBold+ansiGreen, "🎉 Migration completed successfully."))
	fmt.Println(terminalStyle(ansiGreen, "✅ Database schema is up to date."))
	fmt.Println()
	return nil
}

func buildRouter(cfg config.Config, postgresStore *postgresstore.Store, redisStore *redisstore.Store) *gin.Engine {
	router := gin.New()
	router.Use(gin.Logger(), gin.Recovery())

	authMiddleware := middleware.NewAuth(cfg, postgresStore)
	authController := controller.NewAuthController(postgresStore, cfg, authMiddleware)
	userController := controller.NewUserController(postgresStore)
	repositoryController := controller.NewRepositoryController(cfg, postgresStore, redisStore)
	penalyzeSyncController := controller.NewPenalyzeSyncController(cfg, postgresStore)

	scannerSyncController := controller.NewScannerSyncController(cfg, postgresStore, service.NewNotifier(cfg))
	api := router.Group("/api")
	api.GET("/school-years", repositoryController.SchoolYears)
	scannerCors := func(c *gin.Context) {
		c.Header("Access-Control-Allow-Origin", "*")
		c.Header("Access-Control-Allow-Headers", "Content-Type, X-Scanner-Key")
		c.Header("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
	api.OPTIONS("/scanner-sync/*path", scannerCors)
	scannerSync := api.Group("/scanner-sync", scannerCors, authMiddleware.RequireScannerKey())
	scannerSync.GET("/ping", scannerSyncController.Ping)
	scannerSync.GET("/school-years", scannerSyncController.SchoolYears)
	scannerSync.POST("/devices", scannerSyncController.RegisterDevice)
	scannerSync.GET("/devices/:deviceId/status", scannerSyncController.DeviceStatus)
	scannerSync.POST("/batches", scannerSyncController.StartBatch)
	scannerSync.POST("/batches/:batchId/records", scannerSyncController.UploadRecords)
	scannerSync.POST("/batches/:batchId/complete", scannerSyncController.CompleteBatch)
	api.GET("/health", func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
		defer cancel()

		if err := postgresStore.Ping(ctx); err != nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{"status": "unavailable", "error": "postgres unavailable"})
			return
		}
		if err := redisStore.Ping(ctx); err != nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{"status": "unavailable", "error": "redis unavailable"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "ok", "time": time.Now().In(cfg.Location)})
	})

	authRoutes := api.Group("/auth")
	authRoutes.POST("/login", authController.Login)
	authRoutes.POST("/logout", authController.Logout)

	api.GET("/users/me", authMiddleware.Optional(), userController.Me)
	users := api.Group("/users", authMiddleware.RequireAdmin())
	users.GET("", userController.ListAdmins)
	users.GET("/:id", userController.GetAdmin)
	users.POST("", userController.CreateAdmin)
	users.PATCH("/:id", userController.UpdateAdmin)
	users.DELETE("/:id", userController.DeleteAdmin)

	repositories := api.Group("/repositories")
	repositories.GET("", repositoryController.List)
	repositories.GET("/:id", repositoryController.Get)
	repositories.GET("/:id/download", authMiddleware.RequireAdmin(), repositoryController.Download)
	// New attendance workbooks are created through authenticated scanner synchronization only.
	repositories.POST("/:id/delete-requests", authMiddleware.Optional(), repositoryController.RequestDelete)
	repositories.PATCH("/:id", authMiddleware.Optional(), repositoryController.Update)
	repositories.POST("/:id/penalyze-reconfirm", authMiddleware.RequireAdmin(), repositoryController.ReconfirmPenalyzeUploaded)
	repositories.DELETE("/:id", authMiddleware.RequireAdmin(), repositoryController.Delete)

	// Integration key is verified independently of browser cookie authentication.
	penalyzeSync := api.Group("/penalyze-sync", authMiddleware.RequireIntegrationKey())
	penalyzeSync.GET("/uploads", penalyzeSyncController.List)
	penalyzeSync.GET("/uploads/:id/download", penalyzeSyncController.Download)
	penalyzeSync.POST("/pending", penalyzeSyncController.MarkPending)
	penalyzeSync.POST("/uploaded", penalyzeSyncController.MarkUploaded)
	penalyzeSync.POST("/reset", penalyzeSyncController.Reset)

	deleteRequests := api.Group("/repository-delete-requests", authMiddleware.RequireAdmin())
	deleteRequests.GET("", repositoryController.ListDeleteRequests)
	deleteRequests.POST("/:id/reject", repositoryController.RejectDeleteRequest)
	deleteRequests.DELETE("/:id", repositoryController.CompleteDeleteRequest)

	previewRoutes := api.Group("/repository-previews")
	previewRoutes.DELETE("/:id", repositoryController.DiscardPreview)

	serveFrontend(router)
	return router
}

func serveFrontend(router *gin.Engine) {
	dist := filepath.Clean("./view/dist")
	index := filepath.Join(dist, "index.html")
	if _, err := os.Stat(index); err != nil {
		return
	}

	assets := filepath.Join(dist, "assets")
	if _, err := os.Stat(assets); err == nil {
		router.Static("/assets", assets)
	}
	router.NoRoute(func(c *gin.Context) {
		if strings.HasPrefix(c.Request.URL.Path, "/api/") {
			c.JSON(http.StatusNotFound, gin.H{"error": "route not found"})
			return
		}
		c.File(index)
	})
}

func ensureAdmin(ctx context.Context, store *postgresstore.Store, email, password string, location *time.Location) error {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" || password == "" {
		return fmt.Errorf("ADMIN_EMAIL and ADMIN_PASSWORD are required")
	}

	_, err := store.GetUserByEmail(ctx, email)
	if err == nil {
		return nil
	}
	if !errors.Is(err, database.ErrNotFound) {
		return err
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	now := time.Now().In(location)
	return store.SaveUser(ctx, model.User{
		ID:           1,
		Email:        email,
		PasswordHash: string(hash),
		Role:         model.AdminRole,
		CreatedAt:    now,
		UpdatedAt:    now,
	})
}
