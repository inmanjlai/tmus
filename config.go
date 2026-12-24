package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
)

// Keep the on-disk schema separate from login and playback state.
type preferences struct {
	Volume     int    `json:"volume"`
	Repeat     bool   `json:"repeat_one"`
	Section    string `json:"section"`
	VolumeStep int    `json:"volume_step"`
	Seek       int    `json:"seek_seconds"`
	HideArt    bool   `json:"hide_artwork"`
	HideLyrics bool   `json:"hide_lyrics"`
}

func loadConfig(path string) (preferences, error) {
	p := preferences{Volume: 75, Section: tabs[0], VolumeStep: 5, Seek: 5}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return p, p.save(path)
	}
	if err != nil {
		return p, err
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if !json.Valid(data) || bytes.Equal(bytes.TrimSpace(data), []byte("null")) {
		return p, errors.New("expected a JSON object")
	}
	if err := dec.Decode(&p); err != nil {
		return p, err
	}
	if p.Volume < 0 || p.Volume > 100 || p.VolumeStep < 1 || p.VolumeStep > 100 || p.Seek < 1 || p.Seek > 3600 {
		return p, errors.New("volume must be 0–100, volume_step 1–100 and seek_seconds 1–3600")
	}
	if !slices.Contains(tabs, p.Section) {
		return p, fmt.Errorf("section must be one of %v", tabs)
	}
	return p, nil
}

func (p preferences) save(path string) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".config-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	enc := json.NewEncoder(f)
	enc.SetIndent("", "  ")
	err = enc.Encode(p)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), path)
}

func (m *model) savePreferences(path string) error {
	p := m.prefs
	p.Volume, p.Repeat, p.Section = m.volume, m.repeat, tabs[m.tab]
	if p == m.prefs {
		return nil
	}
	disk, err := loadConfig(path)
	if err != nil {
		return err
	}
	if disk != m.prefs {
		return errors.New("config changed while tmus was running, keeping external edits")
	}
	return p.save(path)
}
