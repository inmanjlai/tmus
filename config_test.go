package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestConfigRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tmus", "config.json")
	p, e := loadConfig(path)
	if e != nil || p.Volume != 75 {
		t.Fatal(p, e)
	}
	p.HideArt = true
	p.Seek = 12
	if e = p.save(path); e != nil {
		t.Fatal(e)
	}
	m := model{prefs: p, volume: 0, repeat: true, tab: 2}
	if e = m.savePreferences(path); e != nil {
		t.Fatal(e)
	}
	got, e := loadConfig(path)
	if e != nil || got.Volume != 0 || !got.Repeat || got.Section != "Albums" || got.Seek != 12 || !got.HideArt {
		t.Fatal(got, e)
	}
	if e = os.WriteFile(path, []byte(`{"volume":999}`), 0600); e != nil {
		t.Fatal(e)
	}
	if _, e = loadConfig(path); e == nil {
		t.Fatal("invalid volume accepted")
	}
	if e = m.savePreferences(path); e == nil {
		t.Fatal("overwrote invalid config")
	}
}
