package domain

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

var (
	ErrNotFound  = errors.New("not found")
	ErrConflict  = errors.New("conflict")
	ErrForbidden = errors.New("forbidden")
	ErrInvalid   = errors.New("invalid input")
	ErrExpired   = errors.New("expired")
)

type Role string

const (
	RoleOperator Role = "operator"
	RoleAnalyst  Role = "analyst"
)

type AssetState string

const (
	AssetDraft     AssetState = "draft"
	AssetPublished AssetState = "published"
	AssetRevoked   AssetState = "revoked"
)

func (s AssetState) CanMove(to AssetState) bool {
	switch s {
	case AssetDraft:
		return to == AssetPublished
	case AssetPublished:
		return to == AssetRevoked
	default:
		return false
	}
}

type PoolState string

const (
	PoolReady    PoolState = "ready"
	PoolDraining PoolState = "draining"
	PoolRetired  PoolState = "retired"
)

func (s PoolState) CanMove(to PoolState) bool {
	return (s == PoolReady && to == PoolDraining) || (s == PoolDraining && to == PoolRetired)
}

type JobState string

const (
	JobQueued    JobState = "queued"
	JobReserved  JobState = "reserved"
	JobRunning   JobState = "running"
	JobSucceeded JobState = "succeeded"
	JobFailed    JobState = "failed"
	JobCancelled JobState = "cancelled"
)

func (s JobState) Terminal() bool { return s == JobSucceeded || s == JobFailed || s == JobCancelled }
func (s JobState) CanMove(to JobState) bool {
	switch s {
	case JobQueued:
		return to == JobReserved || to == JobCancelled
	case JobReserved:
		return to == JobRunning || to == JobCancelled
	case JobRunning:
		return to == JobSucceeded || to == JobFailed || to == JobCancelled
	default:
		return false
	}
}

type DeliveryState string

const (
	DeliveryPending    DeliveryState = "pending"
	DeliveryValidating DeliveryState = "validating"
	DeliveryReady      DeliveryState = "ready"
	DeliveryDelivered  DeliveryState = "delivered"
	DeliveryRejected   DeliveryState = "rejected"
)

func (s DeliveryState) CanMove(to DeliveryState) bool {
	switch s {
	case DeliveryPending:
		return to == DeliveryValidating
	case DeliveryValidating:
		return to == DeliveryReady || to == DeliveryRejected
	case DeliveryReady:
		return to == DeliveryDelivered
	default:
		return false
	}
}

type User struct {
	ID, OrganizationID, Email, PasswordHash string
	Role                                    Role
	Active                                  bool
	CreatedAt                               time.Time
}
type Session struct {
	ID, UserID, OrganizationID, TokenHash string
	Role                                  Role
	ExpiresAt, RevokedAt                  *time.Time
}
type Asset struct {
	ID, OrganizationID, Name, Classification string
	State                                    AssetState
	RowCount                                 int64
	CreatedAt, UpdatedAt                     time.Time
	Version                                  int
}
type ComputePool struct {
	ID, OrganizationID, Name string
	Capacity                 int64
	Used                     int64
	State                    PoolState
	Version                  int
	CreatedAt                time.Time
}
type AIJob struct {
	ID, OrganizationID, AssetID, PoolID, IdempotencyKey string
	State                                               JobState
	RequestedUnits                                      int64
	StartedAt, FinishedAt                               *time.Time
	ErrorMessage                                        string
	Version                                             int
	CreatedAt                                           time.Time
}
type Delivery struct {
	ID, JobID, AssetID, Target string
	State                      DeliveryState
	Checksum                   string
	CreatedAt, UpdatedAt       time.Time
}

func ValidateName(name string) error {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 160 {
		return fmt.Errorf("%w: name", ErrInvalid)
	}
	return nil
}
func ValidateUnits(units int64) error {
	if units <= 0 || units > 1_000_000 {
		return fmt.Errorf("%w: units", ErrInvalid)
	}
	return nil
}
