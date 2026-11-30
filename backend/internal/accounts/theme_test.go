package accounts

import (
	"context"
	"testing"
)

// C5: only an Organization Administrator sets the theme, to a built-in one,
// and it stays with its organization.
func TestTheme(t *testing.T) {
	s, _ := newTestService(t)
	ctx := context.Background()
	org, _ := s.CreateOrganization(ctx, "Lincoln Elementary PTA", "lincolnpta", "admin@example.org")
	admin := adminOf(t, s, org)
	dana := confirmed(t, s, org, "dana@example.org", "dreyes")
	if org.Theme != ThemeSunbeam {
		t.Fatalf("starting theme %q", org.Theme)
	}
	if err := s.SetTheme(ctx, org, dana.ID, ThemeGreystone); err != ErrForbidden {
		t.Errorf("a member set the theme: %v", err)
	}
	if err := s.SetTheme(ctx, org, admin, "purple"); fieldOf(err) != "theme" {
		t.Errorf("unknown theme: %v", err)
	}
	if err := s.SetTheme(ctx, org, admin, ThemeMoonshadow); err != nil {
		t.Fatal(err)
	}
	got, _ := s.OrganizationBySlug(ctx, "lincolnpta")
	if got.Theme != ThemeMoonshadow {
		t.Errorf("theme after save %q", got.Theme)
	}
	other, _ := s.CreateOrganization(ctx, "Maple Grove Swim Club", "maplegrove", "admin@example.org")
	if o, _ := s.OrganizationBySlug(ctx, other.Slug); o.Theme != ThemeSunbeam {
		t.Errorf("other organization's theme %q", o.Theme)
	}
}
