package main

// Reprise des données d'une version antérieure à vBlogLib, au démarrage.
// Chaque étape est idempotente (rien à faire la deuxième fois) et journalisée.

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"gitea.vlab.bzh/vLab-BZH/vBlogLib/boot"
	"gitea.vlab.bzh/vLab-BZH/vBlogLib/stdapi"

	"github.com/vblogio/excalicloud/internal/storage"
)

// legacyEnv accepte, le temps d'une version, les anciens noms de l'unique
// compte Basic (AUTH_USER, AUTH_PASSWORD) comme administrateur local initial.
func legacyEnv() {
	user, pass := os.Getenv("AUTH_USER"), os.Getenv("AUTH_PASSWORD")
	if user == "" && pass == "" {
		return
	}
	slog.Warn("AUTH_USER et AUTH_PASSWORD sont obsolètes : utiliser ADMIN_USER et ADMIN_PASSWORD " +
		"(l'authentification Basic n'existe plus, les scripts passent par un jeton d'API)")
	if os.Getenv("ADMIN_USER") == "" && user != "" {
		_ = os.Setenv("ADMIN_USER", strings.ToLower(user))
		if os.Getenv("ADMIN_PASSWORD") == "" && os.Getenv("ADMIN_PASSWORD_FILE") == "" {
			_ = os.Setenv("ADMIN_PASSWORD", pass)
		}
	}
}

// migrateUserIDs renomme les identifiants d'utilisateurs d'Excalicloud qui
// diffèrent de ceux de vBlogLib (stdapi.UserID), dans .users/<id> et dans les
// jetons (.tokens.json) :
//   - « local » (compte Basic unique ou instance ouverte) devient ADMIN_USER
//     quand les comptes locaux sont activés ;
//   - « sub-<sub> » (compte OIDC sans e-mail) devient « oidc.<sub> ».
//
// Un dossier cible existant n'est jamais écrasé : l'étape est alors sautée.
func migrateUserIDs(cfg boot.Config) error {
	ren := map[string]string{}
	if cfg.Local() && cfg.AdminUser != "" && cfg.AdminUser != stdapi.LocalUser {
		ren[stdapi.LocalUser] = cfg.AdminUser
	}
	users := filepath.Join(cfg.DataDir, ".users")
	des, err := os.ReadDir(users)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if cfg.UsesOIDC() {
		for _, de := range des {
			if sub, ok := strings.CutPrefix(de.Name(), "sub-"); ok && de.IsDir() && sub != "" {
				ren[de.Name()] = "oidc." + sub
			}
		}
	}
	done := map[string]string{}
	for from, to := range ren {
		src, dst := filepath.Join(users, from), filepath.Join(users, to)
		if _, err := os.Lstat(src); err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				done[from] = to // aucun dossier : les jetons suivent quand même
				continue
			}
			return err
		}
		if _, err := os.Lstat(dst); err == nil {
			slog.Warn("espace personnel non repris : le dossier cible existe déjà", "de", from, "vers", to)
			continue
		}
		if err := os.Rename(src, dst); err != nil {
			return err
		}
		slog.Info("espace personnel repris", "de", from, "vers", to)
		done[from] = to
	}
	return migrateTokenUsers(filepath.Join(cfg.DataDir, ".tokens.json"), done)
}

// migrateTokenUsers réattribue les jetons de .tokens.json selon ren (ancien
// identifiant vers nouveau), sans toucher au reste du fichier.
func migrateTokenUsers(file string, ren map[string]string) error {
	if len(ren) == 0 {
		return nil
	}
	b, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(b, &doc); err != nil {
		return fmt.Errorf("%s invalide : %w", file, err)
	}
	var list []map[string]json.RawMessage
	if raw, ok := doc["tokens"]; ok {
		if err := json.Unmarshal(raw, &list); err != nil {
			return fmt.Errorf("%s invalide : %w", file, err)
		}
	}
	n := 0
	for _, t := range list {
		var id string
		if json.Unmarshal(t["userId"], &id) != nil {
			continue
		}
		if to, ok := ren[id]; ok {
			t["userId"], _ = json.Marshal(to)
			delete(t, "user") // instantané de l'identité : reposé par Resolve
			n++
		}
	}
	if n == 0 {
		return nil
	}
	if doc["tokens"], err = json.Marshal(list); err != nil {
		return err
	}
	out, err := json.MarshalIndent(doc, "", " ")
	if err != nil {
		return err
	}
	tmp := file + ".tmp"
	if err := os.WriteFile(tmp, out, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, file); err != nil {
		return err
	}
	slog.Info("jetons réattribués", "nombre", n, "identifiants", ren)
	return nil
}

// migrateBranding reprend le titre et le logo d'une version antérieure
// (.settings.json, .logo.png) dans les réglages de l'onglet Général, sauf si un
// administrateur en a déjà choisi, puis les efface de l'ancien emplacement.
func migrateBranding(store *storage.Store, settings *stdapi.Settings) error {
	title, logo, err := store.LegacyBranding()
	if err != nil || (title == "" && logo == nil) {
		return err
	}
	if title != "" && settings.Title("") == "" {
		if err := settings.Update(stdapi.SettingsPatch{Title: &title}); err != nil {
			return err
		}
		slog.Info("titre repris dans l'onglet Général", "titre", title)
	}
	if logo != nil && settings.LogoURL() == "" {
		if err := settings.SetLogo(logo); err != nil {
			return err
		}
		slog.Info("logo repris dans l'onglet Général")
	}
	return store.DropLegacyBranding()
}
