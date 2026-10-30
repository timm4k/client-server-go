package database

import (
	"context"
	"fmt"
	"log"
	"os"
	"time"

	"gin-incident-api/internal/model"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func Open(dsn string) (*gorm.DB, error) {
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{
		DisableAutomaticPing: true,
		TranslateError:       true,
		NowFunc:              func() time.Time { return time.Now().UTC() },
		Logger: logger.New(log.New(os.Stdout, "[GORM] ", log.LstdFlags), logger.Config{
			LogLevel:                  logger.Warn,
			SlowThreshold:             time.Second,
			IgnoreRecordNotFoundError: true,
			ParameterizedQueries:      true,
		}),
	})
	if err != nil {
		return nil, fmt.Errorf("could not connect to PostgreSQL")
	}
	pool, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("could not access PostgreSQL connection pool")
	}
	pool.SetMaxOpenConns(10)
	pool.SetMaxIdleConns(5)
	pool.SetConnMaxLifetime(30 * time.Minute)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err = pool.PingContext(ctx); err == nil {
		err = db.WithContext(ctx).AutoMigrate(&model.User{}, &model.Incident{})
	}
	if err != nil {
		closeErr := pool.Close()
		if closeErr != nil {
			log.Printf("Close PostgreSQL pool: %v", closeErr)
		}
		return nil, fmt.Errorf("PostgreSQL readiness or auto-migration failed")
	}
	return db, nil
}
