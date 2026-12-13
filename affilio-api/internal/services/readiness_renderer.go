package services

import (
	"context"
	"time"
)

const readinessRenderTimeout = 8 * time.Second

type ReadinessRenderer interface {
	Render(context.Context, string) (string, error)
}
