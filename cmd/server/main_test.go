package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"gitea.vlab.bzh/vLab-BZH/vBlogLib/boot"
	"gitea.vlab.bzh/vLab-BZH/vBlogLib/stdapi"

	"github.com/vblogio/excalicloud/internal/storage"
)

func TestPublicPaths(t *testing.T) {
	dist := fstest.MapFS{
		"index.html":           {Data: []byte("<html>")},
		"assets/index-abc.js":  {Data: []byte("js")},
		"fonts/Excalifont.ttf": {Data: []byte("f")},
	}
	pub := public(dist)
	cases := map[string]bool{
		"/healthz":              true,
		"/s/abc.def":            true,
		"/api/public/abc.def":   true,
		"/api/me":               true,
		"/api/logo":             true,
		"/assets/index-abc.js":  true,
		"/fonts/Excalifont.ttf": true,
		"/":                     false,
		"/index.html":           false,
		"/api/list":             false,
		"/api/publicx":          false,
		"/assets/":              false, // dossier : pas un fichier statique
		"/inconnu":              false,
		"/.well-known/oauth-protected-resource/mcp": true,
		"/.well-known/oauth-authorization-server":   true,
		"/oauth/register":                           true,
		"/oauth/token":                              true,
		"/oauth/authorize":                          false, // consentement : session requise
		"/mcp":                                      false, // jeton requis
	}
	for p, want := range cases {
		if got := pub(p); got != want {
			t.Errorf("%s : %v, attendu %v", p, got, want)
		}
	}
}

func TestLogPath(t *testing.T) {
	for in, want := range map[string]string{"/s/secret": "/s/…", "/api/public/secret": "/api/public/…", "/api/list": "/api/list"} {
		if got, ok := logPath(in); !ok || got != want || strings.Contains(got, "secret") {
			t.Errorf("%s : %q", in, got)
		}
	}
}

func TestLegacyEnv(t *testing.T) {
	t.Setenv("AUTH_USER", "Cedric")
	t.Setenv("AUTH_PASSWORD", "ancien-mot-de-passe")
	t.Setenv("ADMIN_USER", "")
	t.Setenv("ADMIN_PASSWORD", "")
	legacyEnv()
	if os.Getenv("ADMIN_USER") != "cedric" || os.Getenv("ADMIN_PASSWORD") != "ancien-mot-de-passe" {
		t.Errorf("alias : %q %q", os.Getenv("ADMIN_USER"), os.Getenv("ADMIN_PASSWORD"))
	}
}

func writeTokens(t *testing.T, dir string, users ...string) {
	t.Helper()
	var list []map[string]any
	for i, u := range users {
		list = append(list, map[string]any{"id": string(rune('a' + i)), "userId": u, "hash": "h", "user": map[string]any{"sub": u}})
	}
	b, _ := json.Marshal(map[string]any{"key": "k", "tokens": list})
	if err := os.WriteFile(filepath.Join(dir, ".tokens.json"), b, 0o600); err != nil {
		t.Fatal(err)
	}
}

func tokenUsers(t *testing.T, dir string) []string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, ".tokens.json"))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Key    string           `json:"key"`
		Tokens []map[string]any `json:"tokens"`
	}
	if err := json.Unmarshal(b, &doc); err != nil || doc.Key != "k" {
		t.Fatalf("fichier : %v %s", err, b)
	}
	var out []string
	for _, tk := range doc.Tokens {
		out = append(out, tk["userId"].(string))
	}
	return out
}

func TestMigrateUserIDs(t *testing.T) {
	dir := t.TempDir()
	for _, d := range []string{".users/local/home", ".users/sub-42/home", ".users/a@x.fr/home"} {
		if err := os.MkdirAll(filepath.Join(dir, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeTokens(t, dir, "local", "sub-42", "a@x.fr")
	cfg := boot.Config{DataDir: dir, Mode: boot.ModeBoth, AdminUser: "admin"}
	for i := 0; i < 2; i++ { // idempotent
		if err := migrateUserIDs(cfg); err != nil {
			t.Fatal(err)
		}
	}
	for _, d := range []string{"admin/home", "oidc.42/home", "a@x.fr/home"} {
		if _, err := os.Stat(filepath.Join(dir, ".users", d)); err != nil {
			t.Errorf("%s : %v", d, err)
		}
	}
	if got := strings.Join(tokenUsers(t, dir), " "); got != "admin oidc.42 a@x.fr" {
		t.Errorf("jetons : %s", got)
	}

	// Cible existante : rien n'est écrasé ni réattribué.
	dir = t.TempDir()
	for _, d := range []string{".users/local/home", ".users/admin/home"} {
		if err := os.MkdirAll(filepath.Join(dir, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeTokens(t, dir, "local")
	if err := migrateUserIDs(boot.Config{DataDir: dir, Mode: boot.ModeLocal, AdminUser: "admin"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, ".users/local/home")); err != nil || tokenUsers(t, dir)[0] != "local" {
		t.Errorf("cible existante : %v %v", err, tokenUsers(t, dir))
	}

	// Mode none : « local » reste l'utilisateur unique.
	dir = t.TempDir()
	writeTokens(t, dir, "local")
	if err := migrateUserIDs(boot.Config{DataDir: dir, Mode: boot.ModeNone}); err != nil || tokenUsers(t, dir)[0] != "local" {
		t.Errorf("mode none : %v", err)
	}
}

func TestMigrateBranding(t *testing.T) {
	dir := t.TempDir()
	store, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".settings.json"), []byte(`{"title":"Schémas vLab","channel":"next"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	png := []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01\x08\x06\x00\x00\x00\x1f\x15\xc4\x89\x00\x00\x00\rIDATx\x9cc\xf8\x0f\x00\x00\x01\x01\x00\x05\x18\xd8N\x00\x00\x00\x00IEND\xaeB`\x82")
	if err := os.WriteFile(filepath.Join(dir, ".logo.png"), png, 0o644); err != nil {
		t.Fatal(err)
	}
	settings, err := stdapi.OpenSettings(dir, "closed")
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := migrateBranding(store, settings); err != nil {
			t.Fatal(err)
		}
	}
	if settings.Title("") != "Schémas vLab" || settings.LogoURL() == "" {
		t.Errorf("repris : %q %q", settings.Title(""), settings.LogoURL())
	}
	if title, logo, _ := store.LegacyBranding(); title != "" || logo != nil {
		t.Errorf("ancien emplacement non vidé")
	}
	if st, _ := store.ReadSettings(); st.Channel != "next" {
		t.Errorf("canal perdu : %+v", st)
	}
}
