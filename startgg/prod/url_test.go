package startggprod_test

import (
	"testing"

	startggprod "github.com/AaronLieb/octagon/startgg/prod"
)

func TestSiteURL(t *testing.T) {
	t.Setenv("STARTGG_SITE_URL", "")
	if got := startggprod.SiteURL(); got != "https://www.start.gg" {
		t.Errorf("SiteURL() = %q", got)
	}
	t.Setenv("STARTGG_SITE_URL", "http://127.0.0.1:9/")
	if got := startggprod.SiteURL(); got != "http://127.0.0.1:9" {
		t.Errorf("SiteURL() = %q with STARTGG_SITE_URL set", got)
	}
}
