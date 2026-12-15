package storage

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/vblogio/excalicloud/internal/update"
)

// Paramètres de l'interface (canal d'Excalidraw, tri) et rétention de la
// corbeille, partagés par tous les navigateurs : .settings.json à la racine.
// Le titre et le logo sont gérés par vBlogLib (onglet Général) ; ceux des
// versions précédentes (.settings.json, .logo.png) sont repris au démarrage.

const (
	settingsFile = ".settings.json"
	logoFile     = ".logo.png"

	// MaxTrashDays borne la durée de conservation de la corbeille (en jours).
	MaxTrashDays = 3650
)

// DefaultChannel est le canal npm d'Excalidraw suivi par défaut (versions stables).
const DefaultChannel = "latest"

// DefaultSort est le tri initial de l'explorateur : par nom.
const DefaultSort = "name"

// validSort : tris proposés par l'explorateur (nom, date de modification, taille).
func validSort(sort string) bool {
	return sort == "name" || sort == "modified" || sort == "size"
}

// Settings est l'état exposé au client. Channel est le canal npm d'Excalidraw (latest ou next) dont l'interface
// signale les nouvelles versions. TrashDays est la durée de conservation des
// éléments de la corbeille (0 : jusqu'à ce qu'on la vide). Sort est le tri
// appliqué à l'ouverture de l'explorateur (name, modified ou size).
type Settings struct {
	Channel   string `json:"channel"`
	TrashDays int    `json:"trashDays"`
	Sort      string `json:"sort"`
}

type settingsDisk struct {
	Title     string `json:"title,omitempty"` // hérité : repris par vBlogLib au démarrage
	Channel   string `json:"channel,omitempty"`
	TrashDays int    `json:"trashDays,omitempty"`
	Sort      string `json:"sort,omitempty"`
}

func (s *Store) readSettingsDisk() (settingsDisk, error) {
	var d settingsDisk
	b, err := os.ReadFile(filepath.Join(s.root, settingsFile))
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return d, err
	default:
		if err := json.Unmarshal(b, &d); err != nil {
			return d, fmt.Errorf("%s : %w", settingsFile, err)
		}
	}
	return d, nil
}

// updateSettings applique edit au fichier de paramètres (lecture, modification,
// écriture atomique) sous le verrou du Store.
func (s *Store) updateSettings(edit func(*settingsDisk)) (Settings, error) {
	s.settingsMu.Lock()
	defer s.settingsMu.Unlock()
	d, err := s.readSettingsDisk()
	if err != nil {
		return Settings{}, err
	}
	edit(&d)
	b, err := json.Marshal(d)
	if err != nil {
		return Settings{}, err
	}
	if err := atomicWrite(filepath.Join(s.root, settingsFile), b); err != nil {
		return Settings{}, err
	}
	return s.ReadSettings()
}

// ReadSettings renvoie les paramètres courants (valeurs par défaut si absents).
func (s *Store) ReadSettings() (Settings, error) {
	d, err := s.readSettingsDisk()
	if err != nil {
		return Settings{}, err
	}
	st := Settings{Channel: d.Channel, TrashDays: d.TrashDays, Sort: d.Sort}
	if !update.ValidChannel(st.Channel) {
		st.Channel = DefaultChannel
	}
	if !validSort(st.Sort) {
		st.Sort = DefaultSort
	}
	return st, nil
}

// WriteChannel enregistre le canal npm d'Excalidraw suivi (latest ou next).
func (s *Store) WriteChannel(channel string) (Settings, error) {
	if !update.ValidChannel(channel) {
		return Settings{}, fmt.Errorf("%w : canal %q (latest ou next)", ErrInvalidPath, channel)
	}
	return s.updateSettings(func(d *settingsDisk) { d.Channel = channel })
}

// WriteSort enregistre le tri par défaut de l'explorateur (name, modified ou size).
func (s *Store) WriteSort(sort string) (Settings, error) {
	if !validSort(sort) {
		return Settings{}, fmt.Errorf("%w : tri %q (name, modified ou size)", ErrInvalidPath, sort)
	}
	return s.updateSettings(func(d *settingsDisk) { d.Sort = sort })
}

// WriteTrashDays règle la purge automatique de la corbeille (0 : désactivée).
func (s *Store) WriteTrashDays(days int) (Settings, error) {
	if days < 0 || days > MaxTrashDays {
		return Settings{}, fmt.Errorf("%w : durée de 0 à %d jours", ErrInvalidPath, MaxTrashDays)
	}
	return s.updateSettings(func(d *settingsDisk) { d.TrashDays = days })
}

// LegacyBranding renvoie le titre et le logo PNG enregistrés par les versions
// antérieures à vBlogLib (.settings.json et .logo.png), absents : "" et nil.
func (s *Store) LegacyBranding() (title string, logo []byte, err error) {
	d, err := s.readSettingsDisk()
	if err != nil {
		return "", nil, err
	}
	logo, err = os.ReadFile(filepath.Join(s.root, logoFile))
	if errors.Is(err, fs.ErrNotExist) {
		err = nil
	}
	return d.Title, logo, err
}

// DropLegacyBranding efface le titre et le logo hérités, une fois repris par
// les réglages de vBlogLib.
func (s *Store) DropLegacyBranding() error {
	if _, err := s.updateSettings(func(d *settingsDisk) { d.Title = "" }); err != nil {
		return err
	}
	if err := os.Remove(filepath.Join(s.root, logoFile)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}
