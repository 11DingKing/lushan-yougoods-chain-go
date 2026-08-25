package domain

import (
	"testing"
	"time"

	"github.com/11DingKing/lushan-yougoods-chain-go/internal/apperror"
)

func TestParseRoleAcceptsBusinessRoles(t *testing.T) {
	t.Parallel()
	cases := []struct {
		input string
		want  Role
	}{
		{"producer", RoleProducer},
		{" INHERITOR ", RoleInheritor},
		{"Designer", RoleDesigner},
		{"store", RoleStore},
		{"inspector", RoleInspector},
		{"settlement", RoleSettlement},
	}
	for _, tc := range cases {
		t.Run(tc.input, func(t *testing.T) {
			got, err := ParseRole(tc.input)
			if err != nil {
				t.Fatalf("ParseRole returned error: %v", err)
			}
			if got != tc.want {
				t.Fatalf("role = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestParseRoleRejectsAdministrativeAndUnknownRoles(t *testing.T) {
	t.Parallel()
	for _, input := range []string{"", "admin", "root", "viewer", "store_manager"} {
		if _, err := ParseRole(input); !apperror.IsCode(err, apperror.CodeValidation) {
			t.Fatalf("ParseRole(%q) error = %v, want validation", input, err)
		}
	}
}

func TestUserCanRequiresActiveMatchingRole(t *testing.T) {
	t.Parallel()
	user := User{ID: 7, Role: RoleInspector, Active: true}
	if !user.Can(RoleInspector) {
		t.Fatal("active inspector should be permitted")
	}
	if !user.Can(RoleStore, RoleInspector) {
		t.Fatal("one matching role should be sufficient")
	}
	if user.Can(RoleProducer, RoleSettlement) {
		t.Fatal("unlisted roles must not be permitted")
	}
	user.Active = false
	if user.Can(RoleInspector) {
		t.Fatal("inactive user must not be permitted")
	}
}

func TestSessionUsableHonorsRevocationAndExclusiveExpiry(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 8, 25, 9, 0, 0, 0, time.UTC)
	session := Session{ExpiresAt: now.Add(time.Hour)}
	if err := session.Usable(now); err != nil {
		t.Fatalf("fresh session rejected: %v", err)
	}
	if err := session.Usable(session.ExpiresAt.Add(-time.Nanosecond)); err != nil {
		t.Fatalf("session before expiry rejected: %v", err)
	}
	if err := session.Usable(session.ExpiresAt); !apperror.IsCode(err, apperror.CodeExpired) {
		t.Fatalf("expiry boundary error = %v, want expired", err)
	}
	revoked := now.Add(time.Minute)
	session.RevokedAt = &revoked
	if err := session.Usable(now); !apperror.IsCode(err, apperror.CodeUnauthenticated) {
		t.Fatalf("revoked session error = %v, want unauthenticated", err)
	}
}

func TestRequestRoleMatrixIsMateriallyDifferent(t *testing.T) {
	t.Parallel()
	roles := []Role{RoleProducer, RoleInheritor, RoleDesigner, RoleStore, RoleInspector, RoleSettlement}
	seen := map[Role]bool{}
	for _, role := range roles {
		parsed, err := ParseRole(string(role))
		if err != nil {
			t.Fatalf("parse %q: %v", role, err)
		}
		if seen[parsed] {
			t.Fatalf("role %q duplicated", parsed)
		}
		seen[parsed] = true
	}
	if len(seen) != 6 {
		t.Fatalf("role count = %d, want 6", len(seen))
	}
}
