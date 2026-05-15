package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCanvasResizePreservesCells(t *testing.T) {
	c := newCanvas(2, 2)
	c.Set(point{x: 1, y: 1}, newCell('x', 2))

	c.Resize(4, 3)

	if got := c.At(point{x: 1, y: 1}); got.Rune() != 'x' || got.Color != 2 {
		t.Fatalf("expected preserved cell, got %#v", got)
	}
	if c.Width != 4 || c.Height != 3 {
		t.Fatalf("expected 4x3 canvas, got %dx%d", c.Width, c.Height)
	}
}

func TestFillReplacesConnectedRegion(t *testing.T) {
	c := newCanvas(4, 3)
	c.DrawLine(point{x: 2, y: 0}, point{x: 2, y: 2}, '#', 1)

	c.Fill(point{x: 0, y: 1}, newCell('o', 3))

	if got := c.At(point{x: 0, y: 1}); got.Rune() != 'o' {
		t.Fatalf("expected left side fill, got %q", got.Rune())
	}
	if got := c.At(point{x: 3, y: 1}); got.Rune() != ' ' {
		t.Fatalf("expected right side to remain empty, got %q", got.Rune())
	}
}

func TestShapesDrawExpectedCells(t *testing.T) {
	c := newCanvas(6, 4)
	c.DrawRect(rect{x: 1, y: 1, width: 4, height: 3}, '#', 1)

	for _, p := range []point{{x: 1, y: 1}, {x: 4, y: 1}, {x: 1, y: 3}, {x: 4, y: 3}} {
		if got := c.At(p); got.Rune() != '#' {
			t.Fatalf("expected rectangle corner at %#v, got %q", p, got.Rune())
		}
	}

	c.DrawLine(point{x: 0, y: 0}, point{x: 5, y: 0}, '-', 2)
	if got := c.At(point{x: 5, y: 0}); got.Rune() != '-' || got.Color != 2 {
		t.Fatalf("expected line endpoint, got %#v", got)
	}
}

func TestNativeRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "test.draw.json")
	c := newCanvas(3, 2)
	c.Set(point{x: 2, y: 1}, newHexCell('@', "#12abef"))

	if err := c.SaveNative(path); err != nil {
		t.Fatalf("save native: %v", err)
	}
	loaded, err := loadNative(path)
	if err != nil {
		t.Fatalf("load native: %v", err)
	}

	if got := loaded.At(point{x: 2, y: 1}); got.Rune() != '@' || got.ColorHex() != "#12abef" {
		t.Fatalf("expected round-tripped cell, got %#v", got)
	}
}

func TestParseHexColor(t *testing.T) {
	got, ok := parseHexColor("FF8800")
	if !ok || got != "#ff8800" {
		t.Fatalf("expected normalized hex, got %q %v", got, ok)
	}
	if _, ok := parseHexColor("nope"); ok {
		t.Fatal("expected invalid hex to fail")
	}
}

func TestPathsAndSlug(t *testing.T) {
	paths := pathsForName("Cat Sketch!")
	if paths.Native != filepath.Join(saveDir, "cat-sketch.draw.json") {
		t.Fatalf("unexpected native path %q", paths.Native)
	}
	if got := slug("  Weird / Name  "); got != "weird-name" {
		t.Fatalf("unexpected slug %q", got)
	}
}

func TestUndoRedo(t *testing.T) {
	m := newModel(newCanvas(3, 1), true)
	m.pushHistory()
	m.canvas.Set(point{x: 1, y: 0}, newCell('x', 1))

	m.undoCanvas()
	if got := m.canvas.At(point{x: 1, y: 0}); got.Rune() != ' ' {
		t.Fatalf("expected undo to restore empty cell, got %q", got.Rune())
	}

	m.redoCanvas()
	if got := m.canvas.At(point{x: 1, y: 0}); got.Rune() != 'x' {
		t.Fatalf("expected redo to restore drawn cell, got %q", got.Rune())
	}
}

func TestExportSVG(t *testing.T) {
	withTempCwd(t)

	c := newCanvas(2, 1)
	c.Set(point{x: 0, y: 0}, newCell('x', 1))
	if _, err := saveDrawingFiles("sample", c); err != nil {
		t.Fatalf("save drawing files: %v", err)
	}

	path, err := exportDrawing("sample", "svg")
	if err != nil {
		t.Fatalf("export svg: %v", err)
	}
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read svg: %v", err)
	}
	if !strings.Contains(string(body), "<svg") || !strings.Contains(string(body), ">x</text>") {
		t.Fatalf("expected svg text output, got %s", body)
	}
}

func withTempCwd(t *testing.T) {
	t.Helper()
	original, err := os.Getwd()
	if err != nil {
		t.Fatalf("get cwd: %v", err)
	}
	if err := os.Chdir(t.TempDir()); err != nil {
		t.Fatalf("chdir: %v", err)
	}
	t.Cleanup(func() {
		if err := os.Chdir(original); err != nil {
			t.Fatalf("restore cwd: %v", err)
		}
	})
}
