package quality

import (
	"context"
	"fmt"
	"strings"
	"time"
)

type Result struct {
	Status    string
	Score     int
	Issues    []string
	CheckedAt time.Time
}
type Checker struct{ MinScore int }

func (c Checker) Check(ctx context.Context, payload string) (Result, error) {
	if e := ctx.Err(); e != nil {
		return Result{}, e
	}
	if strings.TrimSpace(payload) == "" {
		return Result{Status: "rejected", Issues: []string{"empty payload"}, CheckedAt: time.Now().UTC()}, nil
	}
	score := 100
	issues := []string{}
	if len(payload) > 1<<20 {
		score = 20
		issues = append(issues, "payload too large")
	}
	if strings.Contains(payload, "secret") {
		score -= 50
		issues = append(issues, "sensitive marker")
	}
	status := "passed"
	if score < c.MinScore || len(issues) > 0 {
		status = "rejected"
	}
	return Result{Status: status, Score: score, Issues: issues, CheckedAt: time.Now().UTC()}, nil
}
func (r Result) Valid() error {
	if r.Status != "passed" {
		return fmt.Errorf("quality rejected: %v", r.Issues)
	}
	return nil
}
