package bootstrap

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/11DingKing/yangquan-digital-infrastructure/internal/storage"
)

func TestBootstrapFailureRollsBackOrganizationAndAccounts(t *testing.T) {
	db, err := storage.Open(filepath.Join(t.TempDir(), "bootstrap.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := storage.Migrate(context.Background(), db); err != nil {
		t.Fatal(err)
	}
	cfg := Config{
		OrganizationName: "Yangquan Operations",
		OperatorEmail:    "operator@yangquan.test", OperatorPassword: "operator-secret",
		AnalystEmail:     "analyst@yangquan.test", AnalystPassword: "analyst-secret",
	}
	if _, err := db.Exec(`CREATE TRIGGER reject_analyst BEFORE INSERT ON users WHEN NEW.role='analyst' BEGIN SELECT RAISE(ABORT, 'analyst blocked'); END`); err != nil {
		t.Fatal(err)
	}
	if err := Apply(context.Background(), db, cfg); err == nil {
		t.Fatal("bootstrap unexpectedly succeeded while analyst persistence was rejected")
	}
	var organizations, operators, analysts int
	if err := db.QueryRow(`SELECT COUNT(*) FROM organizations WHERE name=?`, cfg.OrganizationName).Scan(&organizations); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM users WHERE email=? AND role='operator'`, cfg.OperatorEmail).Scan(&operators); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM users WHERE email=? AND role='analyst'`, cfg.AnalystEmail).Scan(&analysts); err != nil {
		t.Fatal(err)
	}
	if organizations != 0 || operators != 0 || analysts != 0 {
		t.Fatalf("failed bootstrap left persisted identity: organizations=%d operators=%d analysts=%d", organizations, operators, analysts)
	}
	if _, err := db.Exec(`DROP TRIGGER reject_analyst`); err != nil {
		t.Fatal(err)
	}
	if err := Apply(context.Background(), db, cfg); err != nil {
		t.Fatalf("bootstrap retry failed: %v", err)
	}
	var totalUsers, totalOrganizations int
	if err := db.QueryRow(`SELECT COUNT(*) FROM organizations WHERE name=?`, cfg.OrganizationName).Scan(&totalOrganizations); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM users WHERE email IN (?,?)`, cfg.OperatorEmail, cfg.AnalystEmail).Scan(&totalUsers); err != nil {
		t.Fatal(err)
	}
	if totalOrganizations != 1 || totalUsers != 2 {
		t.Fatalf("retry did not create complete identity: organizations=%d users=%d", totalOrganizations, totalUsers)
	}
	if err := Apply(context.Background(), db, cfg); err != nil {
		t.Fatalf("idempotent bootstrap retry failed: %v", err)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM organizations WHERE name=?`, cfg.OrganizationName).Scan(&totalOrganizations); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM users WHERE email IN (?,?)`, cfg.OperatorEmail, cfg.AnalystEmail).Scan(&totalUsers); err != nil {
		t.Fatal(err)
	}
	if totalOrganizations != 1 || totalUsers != 2 {
		t.Fatalf("idempotent bootstrap created duplicates: organizations=%d users=%d", totalOrganizations, totalUsers)
	}
}
