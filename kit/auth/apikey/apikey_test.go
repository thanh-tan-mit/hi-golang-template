package apikey

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/thanh-tan-mit/hi-golang-template/kit/auth"
)

type mapStore struct {
	records map[string]Record
	err     error
}

func (s mapStore) FindByID(_ context.Context, id string) (Record, error) {
	if s.err != nil {
		return Record{}, s.err
	}
	record, ok := s.records[id]
	if !ok {
		return Record{}, ErrKeyNotFound
	}
	return record, nil
}

func authenticate(store Store, key string) (auth.Principal, error) {
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	if key != "" {
		request.Header.Set(HeaderAPIKey, key)
	}
	return NewAuthenticator(store).Authenticate(request)
}

func TestGeneratedKeyAuthenticates(t *testing.T) {
	key, record := GenerateKey("partner-a", "orders:read")
	principal, err := authenticate(mapStore{records: map[string]Record{record.ID: record}}, key)

	if err != nil || principal.Subject != "partner-a" || !principal.HasScope("orders:read") {
		t.Fatalf("%+v %v", principal, err)
	}
}

func TestBadKeysAreRejected(t *testing.T) {
	key, record := GenerateKey("partner-a")
	expired, revoked := record, record
	expired.ExpiresAt = time.Now().Add(-time.Second)
	revoked.IsRevoked = true
	store := func(r Record) Store { return mapStore{records: map[string]Record{r.ID: r}} }

	cases := map[string]struct {
		store Store
		key   string
		want  error
	}{
		"no header":    {store(record), "", auth.ErrNoCredentials},
		"malformed":    {store(record), "abc", auth.ErrUnauthenticated},
		"wrong secret": {store(record), record.ID + ".nope", auth.ErrUnauthenticated},
		"unknown id":   {store(record), "ffff.secret", auth.ErrUnauthenticated},
		"expired":      {store(expired), key, auth.ErrUnauthenticated},
		"revoked":      {store(revoked), key, auth.ErrUnauthenticated},
		"store down":   {mapStore{err: errors.New("db down")}, key, auth.ErrUnavailable},
	}
	for name, tc := range cases {
		if _, err := authenticate(tc.store, tc.key); !errors.Is(err, tc.want) {
			t.Errorf("%s: err = %v, want %v", name, err, tc.want)
		}
	}
}
