package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"gin-incident-api/internal/api"
	"gin-incident-api/internal/config"
	"gin-incident-api/internal/database"

	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"
)

// @title Incident Tracker API
// @version 1.0
// @description Technical incident tracking with PostgreSQL, GORM and JWT authentication
// @BasePath /api/v1
// @securityDefinitions.apikey BearerAuth
// @in header
// @name Authorization
// @description Enter Bearer followed by a space and your JWT token
func main() {
	if err := run(); err != nil {
		log.Print(err)
		os.Exit(1)
	}
}

func run() error {
	if err := godotenv.Load(); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("could not read .env")
	}
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	db, err := database.Open(cfg.DatabaseURL)
	if err != nil {
		return fmt.Errorf("initialize PostgreSQL at %s (database=%s): %w", cfg.DatabaseHost, cfg.DatabaseName, err)
	}
	pool, err := db.DB()
	if err != nil {
		return fmt.Errorf("could not access database pool")
	}
	defer func() {
		if closeErr := pool.Close(); closeErr != nil {
			log.Printf("Close database pool: %v", closeErr)
		}
	}()
	log.Printf("[GORM] Connected to PostgreSQL successfully (host=%s, db=%s)", cfg.DatabaseHost, cfg.DatabaseName)
	log.Print("[GORM] Auto-migration completed: users and incidents")
	gin.SetMode(gin.ReleaseMode)
	router, err := api.NewRouter(db, cfg.JWTSecret, cfg.JWTTTL)
	if err != nil {
		return fmt.Errorf("configure HTTP router: %w", err)
	}
	server := &http.Server{
		Addr:              cfg.Address,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    16 << 10,
	}
	listener, err := net.Listen("tcp", cfg.Address)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", cfg.Address, err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	finished := make(chan error, 1)
	go func() { finished <- server.Serve(listener) }()
	log.Printf("Incident API listening at http://%s", cfg.Address)
	log.Printf("Swagger UI: http://%s/swagger/index.html", cfg.Address)
	select {
	case err = <-finished:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err = server.Shutdown(shutdownCtx); err != nil {
			closeErr := server.Close()
			return errors.Join(fmt.Errorf("HTTP shutdown: %w", err), closeErr)
		}
		err = <-finished
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	}
}
