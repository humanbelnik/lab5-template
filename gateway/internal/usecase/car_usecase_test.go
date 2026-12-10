package usecase

import (
	"context"
	"testing"

	"gateway-service/internal/client"
)

func TestCarUsecaseList_FailsWhenCarsUnavailable(t *testing.T) {
	carsClient := client.NewCarsClient("http://127.0.0.1:1", client.NewHTTPClient())
	u := NewCarUsecase(carsClient)

	if _, err := u.List(context.Background(), 1, 10, false); err == nil {
		t.Fatal("expected error when Cars Service is unavailable")
	}
}
