package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func TestRegisterNormalisesEmail(t *testing.T) {
	f := newRefreshFixture(t)
	register := func(t *testing.T, email string) (int, map[string]any) {
		t.Helper()
		body := fmt.Sprintf(`{"email":%q,"password":"long-enough-password"}`, email)
		resp, err := http.Post(f.server.URL+"/api/auth/register", "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var out map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&out)
		return resp.StatusCode, out
	}

	// The fixture already holds refresh@example.test.
	for _, email := range []string{"Refresh@Example.TEST", "  refresh@example.test  "} {
		if status, out := register(t, email); status != http.StatusConflict {
			t.Fatalf("register(%q) status = %d, want %d; body = %v", email, status, http.StatusConflict, out)
		}
	}

	status, out := register(t, "  New.User@Example.TEST ")
	if status != http.StatusCreated {
		t.Fatalf("register new user status = %d, want %d; body = %v", status, http.StatusCreated, out)
	}
	if out["email"] != "new.user@example.test" {
		t.Fatalf("response email = %v, want new.user@example.test", out["email"])
	}
	stored, err := f.db.Users().GetByEmail(context.Background(), "new.user@example.test")
	if err != nil || stored == nil {
		t.Fatalf("stored user lookup = (%v, %v), want the new user", stored, err)
	}
	if stored.DisplayName != "New.User" {
		t.Fatalf("default display name = %q, want the local part as typed (New.User)", stored.DisplayName)
	}

	if status, out := register(t, "new.user@example.test"); status != http.StatusConflict {
		t.Fatalf("second register status = %d, want %d; body = %v", status, http.StatusConflict, out)
	}
}
