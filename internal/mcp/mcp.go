// Package mcp expose les schémas à un client MCP (Model Context Protocol). Le
// protocole est celui du paquet mcp de vBlogLib ; ce paquet n'apporte que les
// outils d'Excalicloud. L'authentification est faite en amont (jeton Bearer) ;
// les chemins sont ceux de l'utilisateur (storage.Space).
package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"gitea.vlab.bzh/vLab-BZH/vBlogLib/mcp"
	"github.com/vblogio/excalicloud/internal/storage"
)

// Config regroupe ce dont les outils ont besoin.
type Config struct {
	Spaces  *storage.Spaces
	User    func(*http.Request) string // identifiant de l'utilisateur (stdapi.UserID)
	BaseURL func(*http.Request) string // origine publique, pour les liens vers les schémas
	MaxBody int64
	Version string
	// Audit : journal des appels d'outils (facultatif).
	Audit func(ctx context.Context, ev mcp.Event)
}

type reqKey struct{}

// New renvoie le serveur MCP d'Excalicloud, à monter sur /mcp.
func New(c Config) http.Handler {
	srv := &mcp.Server{Name: "excalicloud", Title: "Excalicloud", Version: c.Version,
		Instructions: instructions, MaxBody: c.MaxBody, Audit: c.Audit, ErrorText: errorText}
	for _, t := range tools {
		run := handlers[t.Name]
		t.Handler = func(ctx context.Context, args json.RawMessage) (any, error) {
			// Les outils ont besoin de la requête (origine publique des liens),
			// que le Handler de la lib ne reçoit pas : elle passe par le contexte.
			r, _ := ctx.Value(reqKey{}).(*http.Request)
			if r == nil {
				return nil, errors.New("requête absente du contexte")
			}
			u, err := c.Spaces.For(c.User(r))
			if err != nil {
				return nil, err
			}
			return run(&call{base: c.BaseURL(r), u: u}, args)
		}
		srv.Add(t)
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		srv.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), reqKey{}, r)))
	})
}

// errorText traduit les erreurs du stockage en message utile au modèle ; les
// autres sont journalisées et masquées par la lib.
func errorText(err error) (string, bool) {
	msg := err.Error()
	var tooBig *http.MaxBytesError
	switch {
	case errors.Is(err, storage.ErrNotFound):
		return "introuvable : " + msg, true
	case errors.Is(err, storage.ErrExists):
		return "existe déjà (overwrite: true pour remplacer) : " + msg, true
	case errors.Is(err, storage.ErrInvalidPath), errors.Is(err, storage.ErrInvalidJSON),
		errors.Is(err, storage.ErrNotEmpty), errors.As(err, &tooBig):
		return msg, true
	}
	return "", false
}
