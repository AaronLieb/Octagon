package startgg

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Khan/genqlient/graphql"
)

func TestBadKey(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer old-key" {
			t.Errorf("Authorization = %q", r.Header.Get("Authorization"))
		}
		w.WriteHeader(http.StatusUnauthorized)
		fmt.Fprint(w, `{"data":null}`)
	}))
	defer srv.Close()
	var resp graphql.Response
	err := newClient(srv.URL, "old-key").MakeRequest(context.Background(), &graphql.Request{Query: "{currentUser{id}}"}, &resp)
	if !errors.Is(err, ErrBadKey) {
		t.Errorf("err = %v, want ErrBadKey", err)
	}
}

func TestAPIURL(t *testing.T) {
	t.Setenv("STARTGG_API_URL", "")
	if got := apiURL(); got != "https://api.start.gg/gql/alpha" {
		t.Errorf("apiURL() = %q", got)
	}
	t.Setenv("STARTGG_API_URL", "http://127.0.0.1:9/gql/alpha")
	if got := apiURL(); got != "http://127.0.0.1:9/gql/alpha" {
		t.Errorf("apiURL() = %q with STARTGG_API_URL set", got)
	}
}
