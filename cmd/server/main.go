// Commande server : API de gestion de schémas + frontend Excalidraw embarqué.
// Authentification, comptes, jetons, OAuth MCP, routes standard et middlewares
// viennent de vBlogLib (paquet boot) ; voir .env.example, section « vBlogLib ».
package main

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	vauth "gitea.vlab.bzh/vLab-BZH/vBlogLib/auth"
	"gitea.vlab.bzh/vLab-BZH/vBlogLib/boot"
	vmcp "gitea.vlab.bzh/vLab-BZH/vBlogLib/mcp"
	"gitea.vlab.bzh/vLab-BZH/vBlogLib/stdapi"
	"gitea.vlab.bzh/vLab-BZH/vBlogLib/web"

	"github.com/vblogio/excalicloud/internal/api"
	"github.com/vblogio/excalicloud/internal/mcp"
	"github.com/vblogio/excalicloud/internal/storage"
	"github.com/vblogio/excalicloud/internal/update"
	webfs "github.com/vblogio/excalicloud/web"
)

const (
	appName      = "excalicloud"
	defaultTitle = "Excalidraw"
)

var version = "dev"

// libFiles : fichiers non cachés que vBlogLib écrit dans DATA_DIR, qui est
// aussi la racine de l'arborescence partagée (interdits comme noms à la racine).
var libFiles = []string{"settings.json", "logo"}

// csp : politique de la page d'entrée. web.DefaultPolicy, plus :
//   - 'wasm-unsafe-eval' : Excalidraw compile du WebAssembly (sous-ensembles
//     de polices à l'export SVG/PNG) ;
//   - worker-src blob: : ses workers de découpage de polices ;
//   - connect-src https://libraries.excalidraw.com : import d'une bibliothèque
//     depuis le site officiel (bouton « Parcourir les bibliothèques ») ;
//   - font-src https://esm.sh : Excalidraw déclare chaque police avec deux
//     sources, la copie locale (/fonts, servie) puis esm.sh en secours.
//     Chrome vérifie toutes les sources à la déclaration et signale ~230
//     violations même quand la copie locale charge ; autoriser le secours
//     garde la console lisible sans requête réelle vers esm.sh.
const csp = "default-src 'self'; script-src 'self' 'wasm-unsafe-eval'; style-src 'self' 'unsafe-inline'; " +
	"img-src 'self' data: blob:; font-src 'self' data: https://esm.sh; connect-src 'self' https://libraries.excalidraw.com; " +
	"worker-src 'self' blob:; object-src 'none'; base-uri 'self'; frame-ancestors 'self'"

func fatal(msg string, args ...any) {
	slog.Error(msg, args...)
	os.Exit(1)
}

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))

	// `server healthcheck` : sonde pour l'image distroless (pas de curl/wget).
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		os.Exit(healthcheck(boot.Env("LISTEN_ADDR", ":8080")))
	}

	legacyEnv()
	cfg, err := boot.Load(boot.Config{
		App: appName, Title: defaultTitle,
		// Jetons déjà émis en exc_ (API, connecteurs MCP) : même racine.
		TokenPrefix: "exc",
		// Défaut d'Excalicloud : sans « groups », que certains fournisseurs refusent.
		OIDC: boot.OIDC{Scopes: []string{"openid", "profile", "email"}},
	})
	if err != nil {
		fatal("configuration", "err", err)
	}
	if cfg.PublicURL == "" {
		cfg.PublicURL = originOf(cfg.OIDC.RedirectURL)
	}
	maxMB, err := strconv.ParseInt(boot.Env("MAX_BODY_MB", "50"), 10, 64)
	if err != nil || maxMB <= 0 {
		fatal("MAX_BODY_MB invalide")
	}

	// Identifiants d'utilisateurs hérités (dossiers .users/<id>, jetons) : avant
	// boot.Open, qui charge les jetons.
	if err := migrateUserIDs(cfg); err != nil {
		fatal("reprise des identifiants d'utilisateurs", "err", err)
	}

	store, err := storage.New(cfg.DataDir)
	if err != nil {
		fatal("initialisation du stockage", "dir", cfg.DataDir, "err", err)
	}
	store.Reserved = libFiles
	for _, n := range libFiles {
		if fi, err := os.Lstat(filepath.Join(cfg.DataDir, n)); err == nil && fi.IsDir() {
			slog.Warn("un dossier de la racine porte le nom d'un fichier de vBlogLib : le renommer", "dossier", n)
		}
	}
	// Historique des versions : HISTORY_KEEP versions par schéma (0 : désactivé),
	// au plus une toutes les HISTORY_INTERVAL, purgées après HISTORY_MAX_AGE (0 : jamais).
	if store.History, err = historyPolicy(); err != nil {
		fatal("historique", "err", err)
	}
	// Clé de signature des liens de partage : SHARE_SECRET, sinon DATA_DIR/.share-secret.
	if secret := os.Getenv("SHARE_SECRET"); secret != "" {
		if len(secret) < 16 {
			fatal("SHARE_SECRET trop court (16 caractères minimum)")
		}
		store.SetShareSecret(secret)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	st, err := boot.Open(ctx, cfg)
	if err != nil {
		fatal("démarrage", "err", err)
	}
	if err := migrateBranding(store, st.Settings); err != nil {
		fatal("reprise du titre et du logo", "err", err)
	}
	if st.Accounts != nil && st.Accounts.NeedsSetup() && cfg.Local() {
		slog.Warn("aucun administrateur : le premier compte créé depuis l'écran de connexion le sera " +
			"(ADMIN_USER/ADMIN_PASSWORD pour le créer au démarrage, AUTH_MODE=none derrière un reverse proxy qui authentifie)")
	}

	// Surveillance des nouvelles versions d'Excalidraw (UPDATE_CHECK=false pour désactiver).
	var checker *update.Checker
	if b, err := strconv.ParseBool(boot.Env("UPDATE_CHECK", "true")); err != nil || b {
		interval, err := time.ParseDuration(boot.Env("UPDATE_CHECK_INTERVAL", "12h"))
		if err != nil || interval < time.Minute {
			fatal("UPDATE_CHECK_INTERVAL invalide (ex. 12h, minimum 1m)")
		}
		checker = &update.Checker{
			Registry: boot.Env("NPM_REGISTRY", "https://registry.npmjs.org"),
			Interval: interval,
			Client:   &http.Client{}, // respecte HTTPS_PROXY / NO_PROXY
		}
		go checker.Run(ctx)
	}

	// Routes de vBlogLib : /auth/*, /api/me, /api/account, /api/admin/*, /api/logo,
	// /api/tokens, /oauth/*, /.well-known/*.
	ts := st.TokenServer("Excalicloud", "lire et modifier vos schémas.", "/mcp")
	std := st.API(version)
	std.Homepage = "https://gitea.vlab.bzh/vLab-BZH/excalicloud"
	mux := http.NewServeMux()
	st.Register(mux)
	std.Register(mux)
	ts.Register(mux)

	// Routes de l'application.
	spaces := storage.NewSpaces(store)
	(&api.Handler{
		Store: store, Spaces: spaces, User: stdapi.UserID, Admin: std.IsAdmin,
		MaxBody: maxMB << 20, Update: checker,
		Branding: func() (string, string) { return st.Settings.Title(cfg.Title), st.Settings.LogoURL() },
	}).Register(mux)
	mux.Handle("/mcp", mcp.New(mcp.Config{
		Spaces: spaces, User: stdapi.UserID, BaseURL: ts.BaseURL, MaxBody: maxMB << 20, Version: version,
		Audit: func(ctx context.Context, ev vmcp.Event) {
			slog.Info("mcp", "tool", ev.Tool, "ok", ev.OK, "user", userOf(ctx), "dur_ms", ev.Duration.Milliseconds())
		},
	}))
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("ok")) })
	dist, _ := fs.Sub(webfs.Dist, "dist")
	mux.Handle("/", web.SPA(dist, st.Index(nil, csp)))

	h := st.Handler(mux, ts, public(dist), web.Options{LogPath: logPath})
	slog.Info("démarrage", "addr", cfg.ListenAddr, "data", cfg.DataDir, "auth", cfg.Mode, "version", version,
		"history_keep", store.History.Keep, "history_interval", store.History.Interval.String())
	if err := st.Serve(ctx, h); err != nil && !errors.Is(err, http.ErrServerClosed) {
		fatal("serveur", "err", err)
	}
	slog.Info("arrêt")
}

func userOf(ctx context.Context) string {
	if u := vauth.UserFrom(ctx); u != nil {
		return u.ID
	}
	return stdapi.LocalUser
}

// originOf renvoie l'origine d'une URL absolue (PUBLIC_URL déduite
// d'OIDC_REDIRECT_URL, comme avant vBlogLib), sinon "".
func originOf(raw string) string {
	if u, err := url.Parse(raw); err == nil && u.Scheme != "" && u.Host != "" {
		return u.Scheme + "://" + u.Host
	}
	return ""
}

// public : chemins servis sans session. Ceux de vBlogLib (sonde, /api/me,
// /api/logo, points d'entrée OAuth), plus les schémas partagés (/s/<jeton> et
// son API) et les fichiers statiques du build (code et polices, sans aucune
// donnée), pour que la page de partage se charge aussi en OIDC seul. /mcp
// exige un jeton.
func public(dist fs.FS) func(string) bool {
	return func(p string) bool {
		switch {
		case boot.DefaultPublic(p), strings.HasPrefix(p, "/s/"), strings.HasPrefix(p, "/api/public/"):
			return true
		case strings.HasPrefix(p, "/api/"), p == "/", p == "/index.html":
			return false
		}
		fi, err := fs.Stat(dist, strings.TrimPrefix(path.Clean(p), "/"))
		return err == nil && !fi.IsDir()
	}
}

// logPath masque le jeton des liens de partage dans le journal des requêtes.
func logPath(p string) (string, bool) {
	switch {
	case strings.HasPrefix(p, "/s/"):
		return "/s/…", true
	case strings.HasPrefix(p, "/api/public/"):
		return "/api/public/…", true
	}
	return p, true
}

func historyPolicy() (storage.HistoryPolicy, error) {
	p := storage.DefaultHistory
	keep, err := strconv.Atoi(boot.Env("HISTORY_KEEP", strconv.Itoa(p.Keep)))
	if err != nil || keep < 0 {
		return p, errors.New("HISTORY_KEEP invalide (entier >= 0)")
	}
	p.Keep = keep
	if p.Interval, err = time.ParseDuration(boot.Env("HISTORY_INTERVAL", p.Interval.String())); err != nil || p.Interval < 0 {
		return p, errors.New("HISTORY_INTERVAL invalide (ex. 10m, 0 : à chaque enregistrement)")
	}
	if p.MaxAge, err = time.ParseDuration(boot.Env("HISTORY_MAX_AGE", "0")); err != nil || p.MaxAge < 0 {
		return p, errors.New("HISTORY_MAX_AGE invalide (ex. 2160h, 0 : illimité)")
	}
	return p, nil
}

func healthcheck(addr string) int {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return 1
	}
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "127.0.0.1"
	}
	c := http.Client{Timeout: 3 * time.Second}
	res, err := c.Get("http://" + net.JoinHostPort(host, port) + "/healthz")
	if err != nil {
		return 1
	}
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return 1
	}
	return 0
}
