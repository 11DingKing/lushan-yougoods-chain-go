package domain

import (
	"testing"
	"time"

	"github.com/11DingKing/lushan-yougoods-chain-go/internal/apperror"
)

func validGrant(t *testing.T) CultureGrant {
	t.Helper()
	now := time.Date(2026, 8, 25, 0, 0, 0, 0, time.UTC)
	grant, err := NewCultureGrant("GRANT-1", 10, 20, "heritage", "Jiangxi", now, now.Add(30*24*time.Hour), 100, now)
	if err != nil {
		t.Fatalf("NewCultureGrant: %v", err)
	}
	return grant
}

func TestNewCultureGrantRejectsInvalidWindowsAndScopes(t *testing.T) {
	t.Parallel()
	now := time.Now().UTC()
	cases := []struct {
		name      string
		reference string
		holder    int64
		producer  int64
		category  string
		territory string
		from      time.Time
		until     time.Time
		quota     int
	}{
		{"reference", "", 1, 2, "heritage", "Jiangxi", now, now.Add(time.Hour), 1},
		{"holder", "G", 0, 2, "heritage", "Jiangxi", now, now.Add(time.Hour), 1},
		{"producer", "G", 1, 0, "heritage", "Jiangxi", now, now.Add(time.Hour), 1},
		{"category", "G", 1, 2, "", "Jiangxi", now, now.Add(time.Hour), 1},
		{"territory", "G", 1, 2, "heritage", "", now, now.Add(time.Hour), 1},
		{"reverse window", "G", 1, 2, "heritage", "Jiangxi", now, now, 1},
		{"zero quota", "G", 1, 2, "heritage", "Jiangxi", now, now.Add(time.Hour), 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := NewCultureGrant(tc.reference, tc.holder, tc.producer, tc.category, tc.territory, tc.from, tc.until, tc.quota, now)
			if !apperror.IsCode(err, apperror.CodeValidation) {
				t.Fatalf("error = %v, want validation", err)
			}
		})
	}
}

func TestGrantActivationAndAuthorization(t *testing.T) {
	t.Parallel()
	grant := validGrant(t)
	when := grant.ValidFrom.Add(time.Hour)
	active, err := grant.Activate(when)
	if err != nil {
		t.Fatalf("Activate: %v", err)
	}
	if active.State != GrantActive || active.Version != grant.Version+1 {
		t.Fatalf("active grant = %+v", active)
	}
	if err := active.Authorize(20, "heritage", "jiangxi", 25, when); err != nil {
		t.Fatalf("Authorize covered batch: %v", err)
	}
	if _, err := active.Activate(when); !apperror.IsCode(err, apperror.CodeConflict) {
		t.Fatalf("second activation error = %v", err)
	}
}

func TestGrantAuthorizationChecksEveryScopeDimension(t *testing.T) {
	t.Parallel()
	grant := validGrant(t)
	grant.State = GrantActive
	inside := grant.ValidFrom.Add(time.Hour)
	cases := []struct {
		name      string
		producer  int64
		category  string
		territory string
		quantity  int
		at        time.Time
		code      apperror.Code
	}{
		{"producer", 21, "heritage", "Jiangxi", 1, inside, apperror.CodeForbidden},
		{"category", 20, "creative", "Jiangxi", 1, inside, apperror.CodeForbidden},
		{"territory", 20, "heritage", "Zhejiang", 1, inside, apperror.CodeForbidden},
		{"not started", 20, "heritage", "Jiangxi", 1, grant.ValidFrom.Add(-time.Second), apperror.CodeExpired},
		{"expired", 20, "heritage", "Jiangxi", 1, grant.ValidUntil, apperror.CodeExpired},
		{"zero", 20, "heritage", "Jiangxi", 0, inside, apperror.CodeConflict},
		{"quota", 20, "heritage", "Jiangxi", 101, inside, apperror.CodeConflict},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := grant.Authorize(tc.producer, tc.category, tc.territory, tc.quantity, tc.at)
			if !apperror.IsCode(err, tc.code) {
				t.Fatalf("error = %v, want code %s", err, tc.code)
			}
		})
	}
}

func TestGrantExpiryIsIdempotentAtBoundary(t *testing.T) {
	t.Parallel()
	grant := validGrant(t)
	grant.State = GrantActive
	if _, err := grant.Expire(grant.ValidUntil.Add(-time.Nanosecond)); !apperror.IsCode(err, apperror.CodeConflict) {
		t.Fatalf("early expiry error = %v", err)
	}
	expired, err := grant.Expire(grant.ValidUntil)
	if err != nil {
		t.Fatalf("Expire: %v", err)
	}
	if expired.State != GrantExpired || expired.Version != grant.Version+1 {
		t.Fatalf("expired = %+v", expired)
	}
	again, err := expired.Expire(grant.ValidUntil.Add(time.Hour))
	if err != nil || again.Version != expired.Version {
		t.Fatalf("repeat expiry changed result: %+v, %v", again, err)
	}
}
