package health

import (
	"context"
	"database/sql"
)

type Checker struct{ DB *sql.DB }

func (c Checker) Ready(ctx context.Context) error { return c.DB.PingContext(ctx) }
