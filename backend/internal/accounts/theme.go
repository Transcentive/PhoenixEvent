package accounts

import (
	"context"
	"slices"
)

// Themes (section 12; C5). The three built-in themes; the Organization
// Administrator chooses the organization's theme (7B.6). Added themes (D7)
// and theme inheritance between system, organization and event come later.
const (
	ThemeSunbeam    = "sunbeam"
	ThemeMoonshadow = "moonshadow"
	ThemeGreystone  = "greystone"
)

var builtInThemes = []string{ThemeSunbeam, ThemeMoonshadow, ThemeGreystone}

// SetTheme is C5's Save theme.
func (s *Service) SetTheme(ctx context.Context, org *Organization, actorID, theme string) error {
	if !slices.Contains(builtInThemes, theme) {
		return FieldErrors{{"theme", "Choose a theme."}}
	}
	if ok, err := s.holds(ctx, org, actorID, RoleAdministrator); err != nil || !ok {
		return orForbidden(err)
	}
	if theme == org.Theme {
		return nil
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `UPDATE organizations SET theme = $2, theme_updated_by = $3, theme_updated_at = now() WHERE id = $1`,
		org.ID, theme, actorID); err != nil {
		return err
	}
	if err := audit(ctx, tx, org.ID, actorID, "theme.set", map[string]any{"from": org.Theme, "to": theme}); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	org.Theme = theme
	return nil
}
