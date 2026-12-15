package storage

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestLegacyBranding(t *testing.T) {
	s := newStore(t)
	if st, err := s.ReadSettings(); err != nil || st != (Settings{Channel: DefaultChannel, Sort: DefaultSort}) {
		t.Fatalf("défauts : %+v, %v", st, err)
	}
	if title, logo, err := s.LegacyBranding(); err != nil || title != "" || logo != nil {
		t.Fatalf("rien d'hérité : %q %v %v", title, logo, err)
	}
	// Réglages d'une version antérieure : titre dans .settings.json, logo .logo.png.
	if err := os.WriteFile(filepath.Join(s.root, settingsFile), []byte(`{"title":"Schémas vLab","sort":"size"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(s.root, logoFile), []byte("png"), 0o644); err != nil {
		t.Fatal(err)
	}
	if title, logo, err := s.LegacyBranding(); err != nil || title != "Schémas vLab" || string(logo) != "png" {
		t.Fatalf("hérités : %q %q %v", title, logo, err)
	}
	// Les fichiers de réglages n'apparaissent pas dans l'explorateur.
	if entries, _ := s.List(""); len(entries) != 0 {
		t.Fatalf("réglages visibles : %+v", entries)
	}
	if err := s.DropLegacyBranding(); err != nil {
		t.Fatal(err)
	}
	if title, logo, err := s.LegacyBranding(); err != nil || title != "" || logo != nil {
		t.Fatalf("après reprise : %q %v %v", title, logo, err)
	}
	if st, _ := s.ReadSettings(); st.Sort != "size" {
		t.Fatalf("autres réglages perdus : %+v", st)
	}
}

func TestChannel(t *testing.T) {
	s := newStore(t)
	if _, err := s.WriteSort("size"); err != nil {
		t.Fatal(err)
	}
	st, err := s.WriteChannel("next")
	if err != nil || st.Channel != "next" || st.Sort != "size" {
		t.Fatalf("canal : %+v, %v", st, err)
	}
	if _, err := s.WriteChannel("rc"); !errors.Is(err, ErrInvalidPath) {
		t.Fatalf("canal invalide accepté : %v", err)
	}
	if st, _ := s.ReadSettings(); st.Channel != "next" {
		t.Fatalf("relu : %+v", st)
	}
}

func TestSort(t *testing.T) {
	s := newStore(t)
	if st, _ := s.ReadSettings(); st.Sort != DefaultSort {
		t.Fatalf("tri par défaut : %+v", st)
	}
	if _, err := s.WriteChannel("next"); err != nil {
		t.Fatal(err)
	}
	st, err := s.WriteSort("modified")
	if err != nil || st.Sort != "modified" || st.Channel != "next" {
		t.Fatalf("tri : %+v, %v", st, err)
	}
	if _, err := s.WriteSort("date"); !errors.Is(err, ErrInvalidPath) {
		t.Fatalf("tri invalide accepté : %v", err)
	}
	if st, _ := s.ReadSettings(); st.Sort != "modified" {
		t.Fatalf("relu : %+v", st)
	}
}
