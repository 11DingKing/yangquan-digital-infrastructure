package httpapi

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"github.com/11DingKing/yangquan-digital-infrastructure/internal/config"
	"github.com/11DingKing/yangquan-digital-infrastructure/internal/domain"
	"github.com/11DingKing/yangquan-digital-infrastructure/internal/repository"
	"github.com/11DingKing/yangquan-digital-infrastructure/internal/service"
	"github.com/google/uuid"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"
)

type App struct {
	DB         *sql.DB
	Cfg        config.Config
	Log        *slog.Logger
	Auth       service.Auth
	Assets     service.Assets
	Pools      service.Pools
	Jobs       service.Jobs
	Grants     service.Grants
	Deliveries service.Deliveries
}

func New(db *sql.DB, c config.Config, l *slog.Logger) *App {
	users := repository.Users{DB: db}
	sessions := repository.Sessions{DB: db}
	assets := repository.Assets{DB: db}
	pools := repository.Pools{DB: db}
	jobs := repository.Jobs{DB: db}
	audit := repository.Audit{DB: db}
	outbox := repository.Outbox{DB: db}
	return &App{DB: db, Cfg: c, Log: l, Auth: service.Auth{Users: users, Sessions: sessions, TTL: c.SessionTTL}, Assets: service.Assets{Repo: assets, Audit: audit}, Pools: service.Pools{Repo: pools}, Jobs: service.Jobs{DB: db, Assets: assets, Pools: pools, Jobs: jobs, Audit: audit, Outbox: outbox}, Grants: service.Grants{DB: db}, Deliveries: service.Deliveries{DB: db}}
}
func (a *App) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", a.health)
	mux.HandleFunc("GET /readyz", a.ready)
	mux.HandleFunc("POST /v1/auth/login", a.login)
	mux.Handle("POST /v1/auth/logout", a.auth(http.HandlerFunc(a.logout)))
	mux.Handle("/v1/assets", a.auth(http.HandlerFunc(a.assets)))
	mux.Handle("/v1/compute/pools", a.auth(http.HandlerFunc(a.pools)))
	mux.Handle("/v1/jobs", a.auth(http.HandlerFunc(a.jobs)))
	return a.recover(a.requestID(mux))
}
func (a *App) health(w http.ResponseWriter, _ *http.Request) {
	write(w, 200, map[string]string{"status": "ok"})
}
func (a *App) ready(w http.ResponseWriter, r *http.Request) {
	if e := a.DB.PingContext(r.Context()); e != nil {
		writeErr(w, 503, "not_ready", e)
		return
	}
	write(w, 200, map[string]string{"status": "ready"})
}
func (a *App) login(w http.ResponseWriter, r *http.Request) {
	var in struct{ Email, Password string }
	if !decode(r, &in) {
		writeErr(w, 400, "invalid_json", domain.ErrInvalid)
		return
	}
	u, s, e := a.Auth.Login(r.Context(), in.Email, in.Password)
	if e != nil {
		writeErr(w, status(e), code(e), e)
		return
	}
	write(w, 200, map[string]any{"token": s.TokenHash, "expires_at": s.ExpiresAt, "role": u.Role})
}
func (a *App) logout(w http.ResponseWriter, r *http.Request) {
	s, ok := session(r.Context())
	if !ok {
		writeErr(w, 401, "unauthorized", domain.ErrForbidden)
		return
	}
	// Only report success after the revocation has taken effect. A failed or
	// interrupted logout must not return 204: the client retries after recovery.
	if e := a.Auth.Logout(r.Context(), s); e != nil {
		writeErr(w, status(e), code(e), e)
		return
	}
	write(w, 204, nil)
}
func (a *App) assets(w http.ResponseWriter, r *http.Request) {
	user, _ := session(r.Context())
	switch r.Method {
	case http.MethodGet:
		out, e := a.Assets.Repo.List(r.Context(), user.OrganizationID, 50)
		if e != nil {
			writeErr(w, 500, "asset_list", e)
			return
		}
		write(w, 200, out)
	case http.MethodPost:
		if user.Role != domain.RoleOperator {
			writeErr(w, http.StatusForbidden, "forbidden", domain.ErrForbidden)
			return
		}
		var in struct {
			Name, Classification string
			RowCount             int64
		}
		if !decode(r, &in) {
			writeErr(w, 400, "invalid_json", domain.ErrInvalid)
			return
		}
		out, e := a.Assets.Create(r.Context(), user.OrganizationID, in.Name, in.Classification, in.RowCount)
		if e != nil {
			writeErr(w, status(e), code(e), e)
			return
		}
		write(w, 201, out)
	case http.MethodPatch:
		id := strings.TrimPrefix(r.URL.Path, "/v1/assets/")
		out, e := a.Assets.Publish(r.Context(), id)
		if e != nil {
			writeErr(w, status(e), code(e), e)
			return
		}
		write(w, 200, out)
	}
}
func (a *App) pools(w http.ResponseWriter, r *http.Request) {
	user, _ := session(r.Context())
	if r.Method == http.MethodPost {
		if user.Role != domain.RoleOperator {
			writeErr(w, http.StatusForbidden, "forbidden", domain.ErrForbidden)
			return
		}
		var in struct {
			Name     string
			Capacity int64
		}
		if !decode(r, &in) {
			writeErr(w, 400, "invalid_json", domain.ErrInvalid)
			return
		}
		p, e := a.Pools.Create(r.Context(), user.OrganizationID, in.Name, in.Capacity)
		if e != nil {
			writeErr(w, status(e), code(e), e)
			return
		}
		write(w, 201, p)
		return
	}
	writeErr(w, 405, "method_not_allowed", domain.ErrInvalid)
}
func (a *App) jobs(w http.ResponseWriter, r *http.Request) {
	user, _ := session(r.Context())
	if r.Method == http.MethodPost {
		if user.Role != domain.RoleOperator {
			writeErr(w, http.StatusForbidden, "forbidden", domain.ErrForbidden)
			return
		}
		var in struct {
			AssetID, PoolID, IdempotencyKey string
			Units                           int64
		}
		if !decode(r, &in) {
			writeErr(w, 400, "invalid_json", domain.ErrInvalid)
			return
		}
		j, e := a.Jobs.Plan(r.Context(), user.OrganizationID, user.ID, in.AssetID, in.PoolID, in.IdempotencyKey, in.Units)
		if e != nil {
			writeErr(w, status(e), code(e), e)
			return
		}
		write(w, 201, j)
		return
	}
	id := strings.TrimPrefix(r.URL.Path, "/v1/jobs/")
	j, e := a.Jobs.Jobs.Get(r.Context(), id)
	if e != nil {
		writeErr(w, status(e), code(e), e)
		return
	}
	write(w, 200, j)
}
func (a *App) auth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw := strings.TrimSpace(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer"))
		if raw == "" {
			writeErr(w, 401, "unauthorized", domain.ErrForbidden)
			return
		}
		s, e := a.Auth.Sessions.Find(r.Context(), hash(raw))
		if e != nil || s.RevokedAt != nil || s.ExpiresAt == nil || time.Now().After(*s.ExpiresAt) {
			writeErr(w, 401, "unauthorized", domain.ErrForbidden)
			return
		}
		ctx := context.WithValue(r.Context(), sessionKey{}, s)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}
func (a *App) requestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get("X-Request-ID")
		if id == "" {
			id = uuid.NewString()
		}
		w.Header().Set("X-Request-ID", id)
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), requestIDKey{}, id)))
	})
}
func (a *App) recover(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if v := recover(); v != nil {
				a.Log.Error("panic", "value", v)
				writeErr(w, 500, "internal", errors.New("internal server error"))
			}
		}()
		next.ServeHTTP(w, r)
	})
}

type sessionKey struct{}
type requestIDKey struct{}

func session(ctx context.Context) (domain.Session, bool) {
	v, ok := ctx.Value(sessionKey{}).(domain.Session)
	return v, ok
}
func decode(r *http.Request, v any) bool {
	return json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(v) == nil
}
func write(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if v != nil {
		_ = json.NewEncoder(w).Encode(v)
	}
}
func writeErr(w http.ResponseWriter, status int, c string, e error) {
	write(w, status, map[string]string{"code": c, "message": public(e)})
}
func public(e error) string {
	if errors.Is(e, domain.ErrForbidden) {
		return "access denied"
	}
	if errors.Is(e, domain.ErrNotFound) {
		return "resource not found"
	}
	return e.Error()
}
func status(e error) int {
	switch {
	case errors.Is(e, domain.ErrForbidden):
		return 403
	case errors.Is(e, domain.ErrNotFound):
		return 404
	case errors.Is(e, domain.ErrConflict):
		return 409
	case errors.Is(e, domain.ErrInvalid):
		return 400
	default:
		return 500
	}
}
func code(e error) string {
	switch {
	case errors.Is(e, domain.ErrForbidden):
		return "forbidden"
	case errors.Is(e, domain.ErrNotFound):
		return "not_found"
	case errors.Is(e, domain.ErrConflict):
		return "conflict"
	case errors.Is(e, domain.ErrInvalid):
		return "invalid"
	default:
		return "internal"
	}
}
func hash(v string) string { h := sha256.Sum256([]byte(v)); return hex.EncodeToString(h[:]) }
