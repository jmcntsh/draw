package main

import (
	"encoding/json"
	"fmt"
	"html"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

type point struct {
	x int
	y int
}

type rect struct {
	x      int
	y      int
	width  int
	height int
}

type cell struct {
	Char  string `json:"char"`
	Color int    `json:"color"`
	Hex   string `json:"hex,omitempty"`
}

type canvas struct {
	Width  int      `json:"width"`
	Height int      `json:"height"`
	Cells  [][]cell `json:"cells"`
}

type drawingFile struct {
	Version int    `json:"version"`
	Canvas  canvas `json:"canvas"`
}

func newCanvas(width, height int) canvas {
	c := canvas{Width: max(1, width), Height: max(1, height)}
	c.Cells = make([][]cell, c.Height)
	for y := range c.Cells {
		c.Cells[y] = make([]cell, c.Width)
		for x := range c.Cells[y] {
			c.Cells[y][x] = emptyCell()
		}
	}
	return c
}

func emptyCell() cell {
	return cell{Char: " "}
}

func newCell(char rune, color int) cell {
	if char == 0 {
		char = ' '
	}
	color = normalizeColor(color)
	return cell{Char: string(char), Color: color, Hex: palette[color].hex}
}

func newHexCell(char rune, hex string) cell {
	if char == 0 {
		char = ' '
	}
	hex = normalizeHex(hex)
	return cell{Char: string(char), Color: -1, Hex: hex}
}

func normalizeColor(color int) int {
	if color < 0 || color >= len(palette) {
		return 0
	}
	return color
}

func (c canvas) Clone() canvas {
	next := newCanvas(c.Width, c.Height)
	for y := range c.Cells {
		copy(next.Cells[y], c.Cells[y])
	}
	return next
}

func (c *canvas) Resize(width, height int) {
	width = max(1, width)
	height = max(1, height)
	next := newCanvas(width, height)
	for y := 0; y < min(height, c.Height); y++ {
		copy(next.Cells[y], c.Cells[y][:min(width, c.Width)])
	}
	*c = next
}

func (c canvas) InBounds(p point) bool {
	return p.x >= 0 && p.x < c.Width && p.y >= 0 && p.y < c.Height
}

func (c canvas) At(p point) cell {
	if !c.InBounds(p) {
		return emptyCell()
	}
	return c.Cells[p.y][p.x]
}

func (c *canvas) Set(p point, next cell) {
	if !c.InBounds(p) {
		return
	}
	c.Cells[p.y][p.x] = next
}

func (c *canvas) Clear() {
	for y := range c.Cells {
		for x := range c.Cells[y] {
			c.Cells[y][x] = emptyCell()
		}
	}
}

func (c canvas) RenderPlain() string {
	var b strings.Builder
	for y, row := range c.Cells {
		if y > 0 {
			b.WriteByte('\n')
		}
		for _, cell := range row {
			b.WriteRune(cell.Rune())
		}
	}
	return b.String()
}

func (c canvas) RenderANSI() string {
	var b strings.Builder
	for y, row := range c.Cells {
		if y > 0 {
			b.WriteByte('\n')
		}
		for _, cell := range row {
			r := cell.Rune()
			if r == ' ' {
				b.WriteRune(r)
				continue
			}
			b.WriteString(cell.Style().Render(string(r)))
		}
	}
	return b.String()
}

func (c canvas) RenderSVG() string {
	const cellWidth = 10
	const cellHeight = 18
	const fontSize = 16

	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="%d" viewBox="0 0 %d %d">`,
		c.Width*cellWidth, c.Height*cellHeight, c.Width*cellWidth, c.Height*cellHeight)
	b.WriteString("\n")
	b.WriteString(`<rect width="100%" height="100%" fill="#111111"/>` + "\n")
	fmt.Fprintf(&b, `<g font-family="Menlo, Consolas, monospace" font-size="%d">`+"\n", fontSize)
	for y, row := range c.Cells {
		for x, cell := range row {
			r := cell.Rune()
			if r == ' ' {
				continue
			}
			fmt.Fprintf(&b, `<text x="%d" y="%d" fill="%s">%s</text>`+"\n",
				x*cellWidth, (y+1)*cellHeight-3, cell.ColorHex(), html.EscapeString(string(r)))
		}
	}
	b.WriteString("</g>\n</svg>\n")
	return b.String()
}

func (c canvas) SaveNative(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	body, err := json.MarshalIndent(drawingFile{Version: 1, Canvas: c}, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(body, '\n'), 0o644)
}

func loadNative(path string) (canvas, error) {
	body, err := os.ReadFile(path)
	if err != nil {
		return canvas{}, err
	}

	var file drawingFile
	if err := json.Unmarshal(body, &file); err != nil {
		return canvas{}, err
	}
	if file.Canvas.Width <= 0 || file.Canvas.Height <= 0 {
		return canvas{}, fmt.Errorf("invalid drawing size")
	}
	if len(file.Canvas.Cells) != file.Canvas.Height {
		return canvas{}, fmt.Errorf("invalid drawing rows")
	}
	for y := range file.Canvas.Cells {
		if len(file.Canvas.Cells[y]) != file.Canvas.Width {
			return canvas{}, fmt.Errorf("invalid drawing row width")
		}
		for x := range file.Canvas.Cells[y] {
			cell := file.Canvas.Cells[y][x]
			if cell.Char == "" {
				cell.Char = " "
			}
			cell.Color = normalizeColor(cell.Color)
			if !isHexColor(cell.Hex) {
				cell.Hex = palette[cell.Color].hex
			}
			file.Canvas.Cells[y][x] = cell
		}
	}
	return file.Canvas, nil
}

func (c cell) Rune() rune {
	for _, r := range c.Char {
		if r == 0 {
			return ' '
		}
		return r
	}
	return ' '
}

func (c cell) IsEmpty() bool {
	return c.Rune() == ' '
}

func (c cell) ColorHex() string {
	if isHexColor(c.Hex) {
		return c.Hex
	}
	return palette[normalizeColor(c.Color)].hex
}

func (c cell) Style() lipgloss.Style {
	return lipgloss.NewStyle().Foreground(lipgloss.Color(c.ColorHex()))
}

func (c *canvas) DrawBrush(center point, size int, char rune, color int) {
	c.DrawBrushCell(center, size, newCell(char, color))
}

func (c *canvas) DrawBrushCell(center point, size int, next cell) {
	radius := max(1, size) / 2
	for y := center.y - radius; y <= center.y+radius; y++ {
		for x := center.x - radius; x <= center.x+radius; x++ {
			c.Set(point{x: x, y: y}, next)
		}
	}
}

func (c *canvas) Erase(center point, size int) {
	radius := max(1, size) / 2
	for y := center.y - radius; y <= center.y+radius; y++ {
		for x := center.x - radius; x <= center.x+radius; x++ {
			c.Set(point{x: x, y: y}, emptyCell())
		}
	}
}

func (c *canvas) DrawLine(from, to point, char rune, color int) {
	c.DrawLineCell(from, to, newCell(char, color))
}

func (c *canvas) DrawLineCell(from, to point, next cell) {
	for _, p := range linePoints(from, to) {
		c.Set(p, next)
	}
}

func (c *canvas) DrawRect(bounds rect, char rune, color int) {
	c.DrawRectCell(bounds, newCell(char, color))
}

func (c *canvas) DrawRectCell(bounds rect, next cell) {
	bounds = bounds.Normalize()
	if bounds.width <= 0 || bounds.height <= 0 {
		return
	}
	x2 := bounds.x + bounds.width - 1
	y2 := bounds.y + bounds.height - 1
	for x := bounds.x; x <= x2; x++ {
		c.Set(point{x: x, y: bounds.y}, next)
		c.Set(point{x: x, y: y2}, next)
	}
	for y := bounds.y; y <= y2; y++ {
		c.Set(point{x: bounds.x, y: y}, next)
		c.Set(point{x: x2, y: y}, next)
	}
}

func (c *canvas) DrawEllipse(bounds rect, char rune, color int) {
	c.DrawEllipseCell(bounds, newCell(char, color))
}

func (c *canvas) DrawEllipseCell(bounds rect, next cell) {
	bounds = bounds.Normalize()
	if bounds.width <= 0 || bounds.height <= 0 {
		return
	}
	rx := float64(max(1, bounds.width-1)) / 2
	ry := float64(max(1, bounds.height-1)) / 2
	cx := float64(bounds.x) + rx
	cy := float64(bounds.y) + ry
	steps := max(16, (bounds.width+bounds.height)*2)
	for i := 0; i < steps; i++ {
		theta := 2 * math.Pi * float64(i) / float64(steps)
		p := point{
			x: int(math.Round(cx + rx*math.Cos(theta))),
			y: int(math.Round(cy + ry*math.Sin(theta))),
		}
		c.Set(p, next)
	}
}

func (c *canvas) Fill(start point, next cell) {
	if !c.InBounds(start) {
		return
	}
	target := c.At(start)
	if target == next {
		return
	}

	queue := []point{start}
	seen := make(map[point]bool)
	for len(queue) > 0 {
		p := queue[0]
		queue = queue[1:]
		if seen[p] || !c.InBounds(p) || c.At(p) != target {
			continue
		}
		seen[p] = true
		c.Set(p, next)
		queue = append(queue,
			point{x: p.x + 1, y: p.y},
			point{x: p.x - 1, y: p.y},
			point{x: p.x, y: p.y + 1},
			point{x: p.x, y: p.y - 1},
		)
	}
}

func (c canvas) Region(bounds rect) [][]cell {
	bounds = bounds.Normalize()
	out := make([][]cell, bounds.height)
	for y := 0; y < bounds.height; y++ {
		out[y] = make([]cell, bounds.width)
		for x := 0; x < bounds.width; x++ {
			out[y][x] = c.At(point{x: bounds.x + x, y: bounds.y + y})
		}
	}
	return out
}

func (c *canvas) ClearRegion(bounds rect) {
	bounds = bounds.Normalize()
	for y := bounds.y; y < bounds.y+bounds.height; y++ {
		for x := bounds.x; x < bounds.x+bounds.width; x++ {
			c.Set(point{x: x, y: y}, emptyCell())
		}
	}
}

func (c *canvas) PasteRegion(origin point, cells [][]cell) {
	for y := range cells {
		for x := range cells[y] {
			if !cells[y][x].IsEmpty() {
				c.Set(point{x: origin.x + x, y: origin.y + y}, cells[y][x])
			}
		}
	}
}

func linePoints(from, to point) []point {
	dx := abs(to.x - from.x)
	dy := -abs(to.y - from.y)
	sx := -1
	if from.x < to.x {
		sx = 1
	}
	sy := -1
	if from.y < to.y {
		sy = 1
	}
	err := dx + dy
	p := from
	points := []point{}
	for {
		points = append(points, p)
		if p == to {
			return points
		}
		e2 := 2 * err
		if e2 >= dy {
			err += dy
			p.x += sx
		}
		if e2 <= dx {
			err += dx
			p.y += sy
		}
	}
}

func rectFromPoints(a, b point) rect {
	x1, x2 := min(a.x, b.x), max(a.x, b.x)
	y1, y2 := min(a.y, b.y), max(a.y, b.y)
	return rect{x: x1, y: y1, width: x2 - x1 + 1, height: y2 - y1 + 1}
}

func (r rect) Normalize() rect {
	if r.width < 0 {
		r.x += r.width + 1
		r.width = -r.width
	}
	if r.height < 0 {
		r.y += r.height + 1
		r.height = -r.height
	}
	return r
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

var hexColorPattern = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

func normalizeHex(value string) string {
	hex, ok := parseHexColor(value)
	if !ok {
		return palette[0].hex
	}
	return hex
}

func parseHexColor(value string) (string, bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", false
	}
	if !strings.HasPrefix(value, "#") {
		value = "#" + value
	}
	value = strings.ToLower(value)
	if !isHexColor(value) {
		return "", false
	}
	return value, true
}

func isHexColor(value string) bool {
	return hexColorPattern.MatchString(value)
}
