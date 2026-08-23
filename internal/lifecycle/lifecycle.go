package lifecycle

import (
	"fmt"
	"time"
)

type Item struct {
	State     string
	ChangedAt time.Time
}

func Move(i Item, to string) (Item, error) {
	allowed := map[string]map[string]bool{"queued": {"running": true, "cancelled": true}, "running": {"succeeded": true, "failed": true, "cancelled": true}}
	if !allowed[i.State][to] {
		return i, fmt.Errorf("illegal transition")
	}
	i.State = to
	i.ChangedAt = time.Now().UTC()
	return i, nil
}
