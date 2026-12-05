package bootstrap

import (
	"net/http"
	"strings"
	"testing"

	"github.com/thanh-tan-mit/hi-golang-template/service/internal/marketrate/constants"
)

func TestUnknownProviderRejected(t *testing.T) {
	_, err := newProviders([]string{"nope"}, http.DefaultClient)
	if err == nil || !strings.Contains(err.Error(), `unknown provider "nope"`) {
		t.Fatalf("err = %v", err)
	}
}

func TestProviderOrderFollowsConfig(t *testing.T) {
	names := []string{constants.ProviderFrankfurter, constants.ProviderCoinbase, constants.ProviderERAPI}
	got, err := newProviders(names, http.DefaultClient)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(names) {
		t.Fatalf("len = %d", len(got))
	}
	for i, name := range names {
		if got[i].Name != name || got[i].Source == nil {
			t.Fatalf("provider %d = %+v", i, got[i])
		}
	}
}
