package authorization

import (
	"github.com/11DingKing/yangquan-digital-infrastructure/internal/domain"
	"testing"
)

func TestAuthorization(t *testing.T) {
	x := New()
	if x.Put(Grant{UserID: "u", AssetID: "a", Expires: 10}) != nil {
		t.Fatal("put")
	}
	if !x.Can("u", "a", 1) || x.Can("u", "a", 10) {
		t.Fatal("expiry")
	}
	if Require(domain.RoleAnalyst, domain.RoleOperator) == nil || Require(domain.RoleOperator, domain.RoleAnalyst) != nil {
		t.Fatal("roles")
	}
}
func TestAuthorizationInput(t *testing.T) {
	if New().Put(Grant{}) == nil {
		t.Fatal("invalid")
	}
}
