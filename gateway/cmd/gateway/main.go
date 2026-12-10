package main

import (
	"log"
	"net/http"
	"time"

	"lab5/auth"

	"gateway-service/internal/client"
	"gateway-service/internal/config"
	deliveryhttp "gateway-service/internal/delivery/http"
	"gateway-service/internal/queue"
	"gateway-service/internal/usecase"
)

const retryInterval = 3 * time.Second

func main() {
	cfg := config.Load()

	validator, err := auth.FromEnv()
	if err != nil {
		log.Fatalf("failed to configure authentication: %v", err)
	}

	carsClient := client.NewCarsClient(cfg.CarsServiceURL, client.NewHTTPClient())
	paymentClient := client.NewPaymentClient(cfg.PaymentServiceURL, client.NewHTTPClient())
	rentalClient := client.NewRentalClient(cfg.RentalServiceURL, client.NewHTTPClient())

	retryQueue := queue.New(retryInterval)
	go retryQueue.Run()

	carUsecase := usecase.NewCarUsecase(carsClient)
	rentalUsecase := usecase.NewRentalUsecase(carsClient, paymentClient, rentalClient, retryQueue)

	carHandler := deliveryhttp.NewCarHandler(carUsecase)
	rentalHandler := deliveryhttp.NewRentalHandler(rentalUsecase)

	router := deliveryhttp.NewRouter(carHandler, rentalHandler)

	server := &http.Server{
		Addr:         ":" + cfg.ServicePort,
		Handler:      validator.Middleware(router),
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 30 * time.Second,
	}

	log.Printf("gateway service listening on port %s", cfg.ServicePort)
	if err := server.ListenAndServe(); err != nil {
		log.Fatalf("server stopped: %v", err)
	}
}
