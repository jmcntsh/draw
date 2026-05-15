package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode"
)

const saveDir = "drawings"

type drawingPaths struct {
	Base   string
	Native string
	ANSI   string
	Plain  string
	SVG    string
}

func pathsForName(name string) drawingPaths {
	base := slug(name)
	if base == "" {
		base = time.Now().Format("2006-01-02-150405")
	}
	base = trimDrawingSuffix(base)
	return drawingPaths{
		Base:   base,
		Native: filepath.Join(saveDir, base+".draw.json"),
		ANSI:   filepath.Join(saveDir, base+".ansi.txt"),
		Plain:  filepath.Join(saveDir, base+".txt"),
		SVG:    filepath.Join(saveDir, base+".svg"),
	}
}

func trimDrawingSuffix(base string) string {
	for _, suffix := range []string{".draw.json", ".ansi.txt", ".txt", ".svg", ".draw", ".json"} {
		base = strings.TrimSuffix(base, suffix)
	}
	return base
}

func resolveNativePath(name string) string {
	if filepath.Ext(name) == ".json" || strings.HasSuffix(name, ".draw.json") {
		if filepath.Dir(name) == "." {
			return filepath.Join(saveDir, name)
		}
		return name
	}
	return pathsForName(name).Native
}

func resolveOpenPath(name string) string {
	if filepath.Dir(name) != "." {
		return name
	}
	paths := pathsForName(name)
	if _, err := os.Stat(paths.ANSI); err == nil {
		return paths.ANSI
	}
	if _, err := os.Stat(paths.Plain); err == nil {
		return paths.Plain
	}
	if _, err := os.Stat(paths.Native); err == nil {
		return paths.Native
	}
	return paths.ANSI
}

func saveDrawingFiles(name string, c canvas) (drawingPaths, error) {
	paths := pathsForName(name)
	if err := os.MkdirAll(saveDir, 0o755); err != nil {
		return paths, err
	}
	if err := c.SaveNative(paths.Native); err != nil {
		return paths, err
	}
	if err := os.WriteFile(paths.ANSI, []byte(c.RenderANSI()+"\n"), 0o644); err != nil {
		return paths, err
	}
	if err := os.WriteFile(paths.Plain, []byte(c.RenderPlain()+"\n"), 0o644); err != nil {
		return paths, err
	}
	return paths, nil
}

func exportDrawing(name string, format string) (string, error) {
	c, err := loadNative(resolveNativePath(name))
	if err != nil {
		return "", err
	}
	paths := pathsForName(name)
	if err := os.MkdirAll(saveDir, 0o755); err != nil {
		return "", err
	}
	switch format {
	case "txt", "plain":
		return paths.Plain, os.WriteFile(paths.Plain, []byte(c.RenderPlain()+"\n"), 0o644)
	case "ansi":
		return paths.ANSI, os.WriteFile(paths.ANSI, []byte(c.RenderANSI()+"\n"), 0o644)
	case "svg":
		return paths.SVG, os.WriteFile(paths.SVG, []byte(c.RenderSVG()), 0o644)
	default:
		return "", fmt.Errorf("unsupported format %q; use txt, ansi, or svg", format)
	}
}

func listDrawings() error {
	entries, err := os.ReadDir(saveDir)
	if os.IsNotExist(err) {
		fmt.Println("No drawings saved yet.")
		return nil
	}
	if err != nil {
		return err
	}

	type drawing struct {
		name    string
		modTime time.Time
	}
	seen := map[string]drawing{}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".draw.json") {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		name := strings.TrimSuffix(entry.Name(), ".draw.json")
		seen[name] = drawing{name: name, modTime: info.ModTime()}
	}
	if len(seen) == 0 {
		fmt.Println("No drawings saved yet.")
		return nil
	}

	drawings := make([]drawing, 0, len(seen))
	for _, drawing := range seen {
		drawings = append(drawings, drawing)
	}
	sort.Slice(drawings, func(i, j int) bool {
		return drawings[i].modTime.After(drawings[j].modTime)
	})
	for _, drawing := range drawings {
		fmt.Printf("%s  %s\n", drawing.modTime.Format("2006-01-02 15:04:05"), drawing.name)
	}
	return nil
}

func openDrawing(name string) error {
	path := resolveOpenPath(name)
	if strings.HasSuffix(path, ".draw.json") {
		c, err := loadNative(path)
		if err != nil {
			return err
		}
		fmt.Println(c.RenderANSI())
		return nil
	}
	body, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	fmt.Print(string(body))
	return nil
}

func slug(name string) string {
	name = strings.TrimSpace(name)
	var b strings.Builder
	lastDash := false
	for _, r := range name {
		switch {
		case unicode.IsLetter(r), unicode.IsDigit(r):
			b.WriteRune(unicode.ToLower(r))
			lastDash = false
		case r == '.', r == '_':
			b.WriteRune(r)
			lastDash = false
		case r == '-', unicode.IsSpace(r):
			if !lastDash && b.Len() > 0 {
				b.WriteByte('-')
				lastDash = true
			}
		}
	}
	return strings.Trim(b.String(), "-.")
}
