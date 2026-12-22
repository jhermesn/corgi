package main

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
)

const (
	target   = "https://example.com/page"
	issuer   = "https://login.example.com"
	audience = "corgi"
	header   = "X-Login-Token"
)

func noAuth(next http.Handler) http.Handler { return next }

func newStore(t *testing.T, slugs ...string) *store {
	t.Helper()
	s, err := openStore(filepath.Join(t.TempDir(), "links.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, slug := range slugs {
		if err := s.add(slug, target, 0); err != nil {
			t.Fatal(err)
		}
	}
	return s
}

func send(handler http.Handler, method, path string, form url.Values, headers map[string]string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, path, strings.NewReader(form.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	for name, value := range headers {
		request.Header.Set(name, value)
	}
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder
}

func TestStore_Reopened_KeepsChanges(t *testing.T) {
	s := newStore(t, "kept", "removed")
	if err := s.remove("removed"); err != nil {
		t.Fatal(err)
	}

	reopened, err := openStore(s.path)
	if err != nil {
		t.Fatal(err)
	}

	if l, found := reopened.get("KEPT"); !found || l.Target != target {
		t.Errorf("kept link = %+v, found %v", l, found)
	}
	if _, found := reopened.get("removed"); found {
		t.Error("the removed link came back")
	}
}

func TestStore_ExpiredLink_IsGoneAndFreesItsSlug(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newStore(t)
		if err := s.add("event", target, time.Hour); err != nil {
			t.Fatal(err)
		}

		time.Sleep(2 * time.Hour)

		if _, found := s.get("event"); found || len(s.list()) != 0 {
			t.Error("the expired link is still active")
		}
		if err := s.add("event", target, 0); err != nil {
			t.Errorf("reusing the slug: %v", err)
		}
	})
}

func TestStore_InvalidLink_IsRejected(t *testing.T) {
	cases := map[string]struct {
		slug, target string
		want         error
	}{
		"taken slug":        {"Taken", target, errSlugTaken},
		"slug with slash":   {"a/b", target, errInvalidSlug},
		"long slug":         {strings.Repeat("a", 51), target, errInvalidSlug},
		"javascript target": {"x", "javascript:alert(1)", errInvalidTarget},
		"relative target":   {"x", "/page", errInvalidTarget},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if err := newStore(t, "taken").add(tc.slug, tc.target, 0); !errors.Is(err, tc.want) {
				t.Errorf("error = %v, want %v", err, tc.want)
			}
		})
	}
}

func TestStore_ConcurrentAdds_KeepEveryLink(t *testing.T) {
	s := newStore(t)
	var wg sync.WaitGroup
	for range 50 {
		wg.Go(func() {
			if err := s.add("", target, 0); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()

	if reopened, err := openStore(s.path); err != nil || len(reopened.list()) != 50 {
		t.Errorf("saved %d links, error %v", len(reopened.list()), err)
	}
}

func TestStore_FailedSave_LeavesMemoryUnchanged(t *testing.T) {
	s := newStore(t)
	s.path = filepath.Join(t.TempDir(), "missing", "links.json")

	if err := s.add("lost", target, 0); err == nil {
		t.Fatal("add succeeded without saving")
	}
	if _, found := s.get("lost"); found {
		t.Error("memory has a link that the disk does not")
	}
}

func TestOpenStore_CorruptFile_Fails(t *testing.T) {
	path := filepath.Join(t.TempDir(), "links.json")
	if err := os.WriteFile(path, []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := openStore(path); err == nil {
		t.Error("a corrupt file was accepted")
	}
}

func TestPublic_Link_RedirectsWithoutCaching(t *testing.T) {
	response := send(publicHandler(newStore(t, "docs")), http.MethodGet, "/docs", nil, nil)

	if response.Code != http.StatusFound || response.Header().Get("Location") != target {
		t.Errorf("got %d to %q", response.Code, response.Header().Get("Location"))
	}
	if response.Header().Get("Cache-Control") != "no-store" {
		t.Error("the redirect can be cached")
	}
}

func TestIcon_IsPublicAndUsedByTheApp(t *testing.T) {
	const baseURL = "https://go.example.com"
	admin := adminHandler(newStore(t), baseURL, noAuth)

	icon := send(publicHandler(newStore(t)), http.MethodGet, "/icon.png", nil, nil)
	manifest := send(admin, http.MethodGet, "/manifest.json", nil, nil).Body.String()
	page := send(admin, http.MethodGet, "/", nil, nil).Body.String()

	if icon.Code != http.StatusOK || icon.Header().Get("Content-Type") != "image/png" {
		t.Errorf("icon: %d %s", icon.Code, icon.Header().Get("Content-Type"))
	}
	if !strings.Contains(manifest, baseURL+"/icon.png") || !strings.Contains(page, `rel="apple-touch-icon" href="`+baseURL+`/icon.png"`) {
		t.Errorf("manifest %s, page %s", manifest, page)
	}
}

func TestPublic_CannotChangeLinks(t *testing.T) {
	s := newStore(t, "docs")
	form := url.Values{"target": {target}, "slug": {"evil"}}
	for _, path := range []string{"/", "/evil", "/delete/docs"} {
		if response := send(publicHandler(s), http.MethodPost, path, form, nil); response.Code < 400 {
			t.Errorf("POST %s: %d", path, response.Code)
		}
	}
	if links := s.list(); len(links) != 1 || links[0].Slug != "docs" {
		t.Errorf("links = %+v", links)
	}
}

func TestAdmin_AddsAndDeletes(t *testing.T) {
	s := newStore(t)
	handler := adminHandler(s, "https://go.example.com", noAuth)

	added := send(handler, http.MethodPost, "/", url.Values{"target": {target}, "slug": {"talk"}, "days": {"7"}}, nil)
	page := send(handler, http.MethodGet, "/", nil, nil).Body.String()
	repeated := send(handler, http.MethodPost, "/", url.Values{"target": {target}, "slug": {"talk"}}, nil)
	deleted := send(handler, http.MethodPost, "/delete/talk", nil, nil)

	if added.Code != http.StatusSeeOther || !strings.Contains(page, "https://go.example.com/talk") || !strings.Contains(page, "Expires") {
		t.Errorf("add: %d, page: %s", added.Code, page)
	}
	if repeated.Code != http.StatusUnprocessableEntity || !strings.Contains(repeated.Body.String(), errSlugTaken.Error()) {
		t.Errorf("repeated slug: %d", repeated.Code)
	}
	if deleted.Code != http.StatusSeeOther || len(s.list()) != 0 {
		t.Errorf("delete: %d, %d links left", deleted.Code, len(s.list()))
	}
}

func TestAdmin_CrossSiteForm_IsRejected(t *testing.T) {
	response := send(adminHandler(newStore(t), "", noAuth), http.MethodPost, "/", url.Values{"target": {target}},
		map[string]string{"Sec-Fetch-Site": "cross-site", "Origin": "https://evil.example"})

	if response.Code != http.StatusForbidden {
		t.Errorf("status = %d, want 403", response.Code)
	}
}

func TestAdmin_RequiresValidToken(t *testing.T) {
	key, forgedKey := newKey(t), newKey(t)
	verifier := oidc.NewVerifier(issuer, &oidc.StaticKeySet{PublicKeys: []crypto.PublicKey{key.Public()}}, &oidc.Config{ClientID: audience})
	handler := adminHandler(newStore(t), "", requireToken(verifier, header))
	later, earlier := time.Now().Add(time.Hour), time.Now().Add(-time.Hour)

	cases := map[string]struct {
		token string
		want  int
	}{
		"valid":            {sign(t, key, issuer, audience, later), http.StatusOK},
		"valid bearer":     {"Bearer " + sign(t, key, issuer, audience, later), http.StatusOK},
		"missing":          {"", http.StatusUnauthorized},
		"expired":          {sign(t, key, issuer, audience, earlier), http.StatusUnauthorized},
		"other audience":   {sign(t, key, issuer, "other", later), http.StatusUnauthorized},
		"other issuer":     {sign(t, key, "https://evil.example", audience, later), http.StatusUnauthorized},
		"forged signature": {sign(t, forgedKey, issuer, audience, later), http.StatusUnauthorized},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if response := send(handler, http.MethodGet, "/", nil, map[string]string{header: tc.token}); response.Code != tc.want {
				t.Errorf("status = %d, want %d", response.Code, tc.want)
			}
		})
	}
}

func TestAdmin_DefaultSettings_FindKeysAndHeader(t *testing.T) {
	key := newKey(t)
	var provider *httptest.Server
	provider = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		answers := map[string]any{
			"/.well-known/openid-configuration": map[string]string{"issuer": provider.URL, "jwks_uri": provider.URL + "/keys"},
			"/keys":                             jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{Key: key.Public(), Algorithm: "RS256"}}},
		}
		if err := json.NewEncoder(w).Encode(answers[r.URL.Path]); err != nil {
			t.Error(err)
		}
	}))
	defer provider.Close()
	verifier, err := newVerifier(provider.URL, audience, "")
	if err != nil {
		t.Fatal(err)
	}
	handler := adminHandler(newStore(t), "", requireToken(verifier, ""))
	token := sign(t, key, provider.URL, audience, time.Now().Add(time.Hour))

	for name, headers := range map[string]map[string]string{
		"Cloudflare Access": {"Cf-Access-Jwt-Assertion": token},
		"bearer token":      {"Authorization": "Bearer " + token},
	} {
		if response := send(handler, http.MethodGet, "/", nil, headers); response.Code != http.StatusOK {
			t.Errorf("%s: %d, want 200", name, response.Code)
		}
	}
	if response := send(handler, http.MethodGet, "/", nil, nil); response.Code != http.StatusUnauthorized {
		t.Errorf("no token: %d, want 401", response.Code)
	}
}

func newKey(t *testing.T) *rsa.PrivateKey {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	return key
}

func sign(t *testing.T, key *rsa.PrivateKey, issuer, audience string, expiry time.Time) string {
	t.Helper()
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: key}, nil)
	if err != nil {
		t.Fatal(err)
	}
	claims := jwt.Claims{Issuer: issuer, Audience: jwt.Audience{audience}, Expiry: jwt.NewNumericDate(expiry)}
	token, err := jwt.Signed(signer).Claims(claims).Serialize()
	if err != nil {
		t.Fatal(err)
	}
	return token
}
