package main

import (
	"database/sql"
	"fmt"
	"log"
	"net/http"
	"time"

	"lab5/auth"

	"cars-service/internal/config"
	deliveryhttp "cars-service/internal/delivery/http"
	"cars-service/internal/repository/postgres"
	"cars-service/internal/usecase"
	_ "github.com/lib/pq"
)

func main() {
	cfg := config.Load()

	validator, err := auth.FromEnv()
	if err != nil {
		log.Fatalf("failed to configure authentication: %v", err)
	}

	db, err := connectWithRetry(cfg, 10, 2*time.Second)
	if err != nil {
		log.Fatalf("failed to connect to database: %v", err)
	}
	defer db.Close()

	if err := postgres.Migrate(db); err != nil {
		log.Fatalf("failed to run migrations: %v", err)
	}

	carRepo := postgres.NewCarRepository(db)
	carUsecase := usecase.NewCarUsecase(carRepo)
	carHandler := deliveryhttp.NewCarHandler(carUsecase)

	router := deliveryhttp.NewRouter(carHandler)

	server := &http.Server{
		Addr:         ":" + cfg.ServicePort,
		Handler:      validator.Middleware(router),
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 10 * time.Second,
	}

	log.Printf("cars service listening on port %s", cfg.ServicePort)
	if err := server.ListenAndServe(); err != nil {
		log.Fatalf("server stopped: %v", err)
	}
}

func connectWithRetry(cfg config.Config, attempts int, delay time.Duration) (*sql.DB, error) {
	dsn := fmt.Sprintf("host=%s port=%s user=%s password=%s dbname=%s sslmode=disable",
		cfg.DBHost, cfg.DBPort, cfg.DBUser, cfg.DBPassword, cfg.DBName)

	var db *sql.DB
	var err error
	for i := 0; i < attempts; i++ {
		db, err = sql.Open("postgres", dsn)
		if err == nil {
			if pingErr := db.Ping(); pingErr == nil {
				return db, nil
			} else {
				err = pingErr
			}
		}
		log.Printf("waiting for database (attempt %d/%d): %v", i+1, attempts, err)
		time.Sleep(delay)
	}
	return nil, err
}
