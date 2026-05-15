package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

const (
	headerHeight  = 1
	footerHeight  = 1
	defaultWidth  = 80
	defaultHeight = 24
)

type toolKind int

const (
	toolBrush toolKind = iota
	toolEraser
	toolLine
	toolRect
	toolEllipse
	toolFill
	toolSelect
)

type inputMode int

const (
	modeDraw inputMode = iota
	modeSave
	modeChar
	modeHex
)

type drawColor struct {
	name  string
	hex   string
	style lipgloss.Style
}

type keyMap struct {
	clear   key.Binding
	save    key.Binding
	color   key.Binding
	brush   key.Binding
	eraser  key.Binding
	line    key.Binding
	rect    key.Binding
	ellipse key.Binding
	fill    key.Binding
	select_ key.Binding
	undo    key.Binding
	redo    key.Binding
	char    key.Binding
	hex     key.Binding
	smaller key.Binding
	bigger  key.Binding
	quit    key.Binding
}

type saveDoneMsg struct {
	paths drawingPaths
	err   error
}

type selectionState struct {
	active   bool
	cells    [][]cell
	origin   point
	original point
}

type model struct {
	canvas canvas
	fixed  bool

	keys          keyMap
	tool          toolKind
	selectedColor int
	customHex     string
	drawChar      rune
	brushSize     int
	status        string

	mode      inputMode
	saveInput textinput.Model
	charInput textinput.Model
	hexInput  textinput.Model

	dragging bool
	start    point
	last     point
	preview  *canvas

	selection selectionState
	undo      []canvas
	redo      []canvas
}

var (
	headerStyle = lipgloss.NewStyle().Bold(true)
	footerStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("241"))

	palette = []drawColor{
		{name: "black", hex: "#000000", style: lipgloss.NewStyle().Foreground(lipgloss.Color("#000000"))},
		{name: "red", hex: "#ff5f5f", style: lipgloss.NewStyle().Foreground(lipgloss.Color("196"))},
		{name: "yellow", hex: "#ffff00", style: lipgloss.NewStyle().Foreground(lipgloss.Color("226"))},
		{name: "green", hex: "#00ff00", style: lipgloss.NewStyle().Foreground(lipgloss.Color("46"))},
		{name: "blue", hex: "#00afff", style: lipgloss.NewStyle().Foreground(lipgloss.Color("39"))},
		{name: "magenta", hex: "#ff00ff", style: lipgloss.NewStyle().Foreground(lipgloss.Color("201"))},
	}
)

func main() {
	c, fixed, ok, err := parseStartup(os.Args[1:])
	if err != nil {
		fmt.Fprintf(os.Stderr, "draw: %v\n", err)
		os.Exit(1)
	}
	if !ok {
		return
	}

	p := tea.NewProgram(newModel(c, fixed), tea.WithAltScreen(), tea.WithMouseCellMotion())
	if _, err := p.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "draw: %v\n", err)
		os.Exit(1)
	}
}

func parseStartup(args []string) (canvas, bool, bool, error) {
	c := newCanvas(defaultWidth, defaultHeight)
	fixed := false
	for len(args) > 0 {
		switch args[0] {
		case "--size":
			if len(args) < 2 {
				return c, fixed, false, fmt.Errorf("usage: draw --size WIDTHxHEIGHT")
			}
			width, height, err := parseSize(args[1])
			if err != nil {
				return c, fixed, false, err
			}
			c = newCanvas(width, height)
			fixed = true
			args = args[2:]
		case "edit":
			if len(args) < 2 {
				return c, fixed, false, fmt.Errorf("usage: draw edit <name>")
			}
			loaded, err := loadNative(resolveNativePath(args[1]))
			if err != nil {
				return c, fixed, false, err
			}
			return loaded, true, true, nil
		case "list", "ls":
			return c, fixed, false, listDrawings()
		case "open", "view":
			if len(args) < 2 {
				return c, fixed, false, fmt.Errorf("usage: draw open <name>")
			}
			return c, fixed, false, openDrawing(args[1])
		case "export":
			if len(args) < 2 {
				return c, fixed, false, fmt.Errorf("usage: draw export <name> --format txt|ansi|svg")
			}
			format := "ansi"
			for i := 2; i < len(args); i++ {
				if args[i] == "--format" && i+1 < len(args) {
					format = args[i+1]
					i++
				}
			}
			path, err := exportDrawing(args[1], format)
			if err == nil {
				fmt.Println(path)
			}
			return c, fixed, false, err
		default:
			return c, fixed, false, fmt.Errorf("unknown command %q; use draw, draw --size 80x24, draw list, draw open <name>, draw edit <name>, or draw export <name> --format txt|ansi|svg", args[0])
		}
	}
	return c, fixed, true, nil
}

func newKeyMap() keyMap {
	return keyMap{
		clear:   key.NewBinding(key.WithKeys("c"), key.WithHelp("c", "clear")),
		save:    key.NewBinding(key.WithKeys("s"), key.WithHelp("s", "save")),
		color:   key.NewBinding(key.WithKeys("tab"), key.WithHelp("tab/1-6", "color")),
		brush:   key.NewBinding(key.WithKeys("b"), key.WithHelp("b", "brush")),
		eraser:  key.NewBinding(key.WithKeys("e"), key.WithHelp("e", "erase")),
		line:    key.NewBinding(key.WithKeys("l"), key.WithHelp("l", "line")),
		rect:    key.NewBinding(key.WithKeys("r"), key.WithHelp("r", "rect")),
		ellipse: key.NewBinding(key.WithKeys("o"), key.WithHelp("o", "ellipse")),
		fill:    key.NewBinding(key.WithKeys("f"), key.WithHelp("f", "fill")),
		select_: key.NewBinding(key.WithKeys("v"), key.WithHelp("v", "select")),
		undo:    key.NewBinding(key.WithKeys("u"), key.WithHelp("u", "undo")),
		redo:    key.NewBinding(key.WithKeys("ctrl+r"), key.WithHelp("ctrl+r", "redo")),
		char:    key.NewBinding(key.WithKeys("x"), key.WithHelp("x", "char")),
		hex:     key.NewBinding(key.WithKeys("h"), key.WithHelp("h", "hex")),
		smaller: key.NewBinding(key.WithKeys("-", "["), key.WithHelp("-", "smaller")),
		bigger:  key.NewBinding(key.WithKeys("+", "=", "]"), key.WithHelp("+", "bigger")),
		quit:    key.NewBinding(key.WithKeys("q", "esc", "ctrl+c"), key.WithHelp("q/esc", "quit")),
	}
}

func newModel(c canvas, fixed bool) model {
	saveInput := textinput.New()
	saveInput.Placeholder = "optional-name"
	saveInput.Prompt = "Save as: "
	saveInput.CharLimit = 80
	saveInput.Width = 40

	charInput := textinput.New()
	charInput.Placeholder = "*"
	charInput.Prompt = "Char: "
	charInput.CharLimit = 1
	charInput.Width = 4

	hexInput := textinput.New()
	hexInput.Placeholder = "#ff8800"
	hexInput.Prompt = "Hex: "
	hexInput.CharLimit = 7
	hexInput.Width = 10

	return model{
		canvas:    c,
		fixed:     fixed,
		keys:      newKeyMap(),
		tool:      toolBrush,
		drawChar:  '*',
		brushSize: 1,
		saveInput: saveInput,
		charInput: charInput,
		hexInput:  hexInput,
	}
}

func (m model) Init() tea.Cmd {
	return nil
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		if !m.fixed {
			m.canvas.Resize(msg.Width, max(1, msg.Height-headerHeight-footerHeight))
		}
		return m, nil
	case tea.KeyMsg:
		if m.mode == modeSave {
			return m.updateSaveName(msg)
		}
		if m.mode == modeChar {
			return m.updateChar(msg)
		}
		if m.mode == modeHex {
			return m.updateHex(msg)
		}
		return m.updateKey(msg)
	case tea.MouseMsg:
		if m.mode != modeDraw {
			return m, nil
		}
		return m.handleMouse(tea.MouseEvent(msg)), nil
	case saveDoneMsg:
		if msg.err != nil {
			m.status = "Save failed: " + msg.err.Error()
			return m, nil
		}
		m.status = "Saved " + msg.paths.Base + "."
		return m, nil
	}
	return m, nil
}

func (m model) updateKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch {
	case key.Matches(msg, m.keys.quit):
		if m.selection.active {
			m.cancelSelection()
			return m, nil
		}
		return m, tea.Quit
	case key.Matches(msg, m.keys.color):
		m.selectedColor = (m.selectedColor + 1) % len(palette)
		m.customHex = ""
		m.status = "Selected " + palette[m.selectedColor].name + "."
	case key.Matches(msg, m.keys.clear):
		m.pushHistory()
		m.canvas.Clear()
		m.clearSelection()
		m.status = "Canvas cleared."
	case key.Matches(msg, m.keys.save):
		return m.beginSave()
	case key.Matches(msg, m.keys.brush):
		m.setTool(toolBrush)
	case key.Matches(msg, m.keys.eraser):
		m.setTool(toolEraser)
	case key.Matches(msg, m.keys.line):
		m.setTool(toolLine)
	case key.Matches(msg, m.keys.rect):
		m.setTool(toolRect)
	case key.Matches(msg, m.keys.ellipse):
		m.setTool(toolEllipse)
	case key.Matches(msg, m.keys.fill):
		m.setTool(toolFill)
	case key.Matches(msg, m.keys.select_):
		m.setTool(toolSelect)
	case key.Matches(msg, m.keys.undo):
		m.undoCanvas()
	case key.Matches(msg, m.keys.redo):
		m.redoCanvas()
	case key.Matches(msg, m.keys.char):
		return m.beginChar()
	case key.Matches(msg, m.keys.hex):
		return m.beginHex()
	case key.Matches(msg, m.keys.smaller):
		m.brushSize = max(1, m.brushSize-1)
		m.status = fmt.Sprintf("Brush size %d.", m.brushSize)
	case key.Matches(msg, m.keys.bigger):
		m.brushSize = min(9, m.brushSize+1)
		m.status = fmt.Sprintf("Brush size %d.", m.brushSize)
	default:
		if idx, ok := colorIndexForKey(msg.String()); ok {
			m.selectedColor = idx
			m.customHex = ""
			m.status = "Selected " + palette[m.selectedColor].name + "."
			return m, nil
		}
		if m.selection.active {
			m.handleSelectionKey(msg)
		}
	}
	return m, nil
}

func (m model) View() string {
	var b strings.Builder
	b.WriteString(headerStyle.Render("draw"))
	b.WriteByte('\n')
	display := m.displayCanvas()
	b.WriteString(display.RenderANSI())
	b.WriteByte('\n')
	b.WriteString(m.footer())
	return b.String()
}

func (m model) displayCanvas() canvas {
	if m.preview != nil {
		return m.preview.Clone()
	}
	display := m.canvas.Clone()
	if m.selection.active {
		display.PasteRegion(m.selection.origin, m.selection.cells)
		bounds := rect{x: m.selection.origin.x, y: m.selection.origin.y, width: selectionWidth(m.selection.cells), height: selectionHeight(m.selection.cells)}
		display.DrawRectCell(bounds, m.currentCell('+'))
	}
	return display
}

func (m model) footer() string {
	if m.mode == modeSave {
		return m.saveInput.View() + footerStyle.Render("  enter save  esc cancel")
	}
	if m.mode == modeChar {
		return m.charInput.View() + footerStyle.Render("  enter set  esc cancel")
	}
	if m.mode == modeHex {
		return m.hexInput.View() + footerStyle.Render("  enter set  esc cancel")
	}

	parts := []string{
		footerStyle.Render(fmt.Sprintf("tool %s", m.toolName())),
		footerStyle.Render(fmt.Sprintf("brush %d (+/- change size)", m.brushSize)),
		footerStyle.Render(fmt.Sprintf("char %q", string(m.drawChar))),
		m.paletteView(),
		footerStyle.Render("b/e/l/r/o/f/v tools"),
		footerStyle.Render("u undo"),
		footerStyle.Render("ctrl+r redo"),
		footerStyle.Render("x char"),
		footerStyle.Render("h hex"),
		footerStyle.Render("s save"),
		footerStyle.Render("q quit"),
	}
	if m.status != "" {
		parts = append([]string{footerStyle.Render(m.status)}, parts...)
	}
	return strings.Join(parts, "  ")
}

func (m model) paletteView() string {
	parts := make([]string, 0, len(palette))
	for i, color := range palette {
		label := fmt.Sprintf("%d %s", i+1, color.name)
		style := color.style
		if m.customHex == "" && i == m.selectedColor {
			label = "[" + label + "]"
			style = style.Bold(true).Underline(true)
		}
		parts = append(parts, style.Render(label))
	}
	if m.customHex != "" {
		parts = append(parts, lipgloss.NewStyle().Foreground(lipgloss.Color(m.customHex)).Bold(true).Underline(true).Render("[hex "+m.customHex+"]"))
	}
	return strings.Join(parts, " ")
}

func (m model) toolName() string {
	switch m.tool {
	case toolBrush:
		return "brush"
	case toolEraser:
		return "eraser"
	case toolLine:
		return "line"
	case toolRect:
		return "rect"
	case toolEllipse:
		return "ellipse"
	case toolFill:
		return "fill"
	case toolSelect:
		return "select"
	default:
		return "unknown"
	}
}

func (m *model) setTool(tool toolKind) {
	m.tool = tool
	m.preview = nil
	m.dragging = false
	m.status = "Selected " + m.toolName() + "."
}

func (m model) beginSave() (tea.Model, tea.Cmd) {
	m.mode = modeSave
	m.saveInput.Reset()
	m.status = "Enter a name, or leave blank for a timestamp."
	return m, m.saveInput.Focus()
}

func (m model) updateSaveName(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "enter":
		m.mode = modeDraw
		m.saveInput.Blur()
		return m, saveDrawing(m.saveInput.Value(), m.displayCanvas())
	case "esc", "ctrl+c":
		m.mode = modeDraw
		m.saveInput.Blur()
		m.status = "Save cancelled."
		return m, nil
	}
	var cmd tea.Cmd
	m.saveInput, cmd = m.saveInput.Update(msg)
	return m, cmd
}

func (m model) beginChar() (tea.Model, tea.Cmd) {
	m.mode = modeChar
	m.charInput.Reset()
	m.status = "Enter one drawing character."
	return m, m.charInput.Focus()
}

func (m model) updateChar(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "enter":
		for _, r := range m.charInput.Value() {
			m.drawChar = r
			break
		}
		m.mode = modeDraw
		m.charInput.Blur()
		m.status = fmt.Sprintf("Drawing character set to %q.", string(m.drawChar))
		return m, nil
	case "esc", "ctrl+c":
		m.mode = modeDraw
		m.charInput.Blur()
		m.status = "Character change cancelled."
		return m, nil
	}
	var cmd tea.Cmd
	m.charInput, cmd = m.charInput.Update(msg)
	return m, cmd
}

func (m model) beginHex() (tea.Model, tea.Cmd) {
	m.mode = modeHex
	m.hexInput.Reset()
	if m.customHex != "" {
		m.hexInput.SetValue(m.customHex)
	}
	m.status = "Enter a hex color like #ff8800."
	return m, m.hexInput.Focus()
}

func (m model) updateHex(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "enter":
		hex, ok := parseHexColor(m.hexInput.Value())
		if !ok {
			m.status = "Invalid hex color."
			return m, nil
		}
		m.customHex = hex
		m.mode = modeDraw
		m.hexInput.Blur()
		m.status = "Selected hex " + hex + "."
		return m, nil
	case "esc", "ctrl+c":
		m.mode = modeDraw
		m.hexInput.Blur()
		m.status = "Hex color cancelled."
		return m, nil
	}
	var cmd tea.Cmd
	m.hexInput, cmd = m.hexInput.Update(msg)
	return m, cmd
}

func (m model) handleMouse(event tea.MouseEvent) model {
	p := point{x: event.X, y: event.Y - headerHeight}
	if event.Action == tea.MouseActionRelease {
		return m.releaseMouse(p)
	}
	if !m.canvas.InBounds(p) {
		return m
	}
	if event.Action == tea.MouseActionPress && event.Button == tea.MouseButtonRight {
		m.tool = toolEraser
	}
	switch event.Action {
	case tea.MouseActionPress:
		if event.Button != tea.MouseButtonLeft && event.Button != tea.MouseButtonRight {
			return m
		}
		m.start = p
		m.last = p
		m.dragging = true
		switch m.tool {
		case toolBrush, toolEraser:
			m.pushHistory()
			m.applyAt(p)
		case toolFill:
			m.pushHistory()
			m.canvas.Fill(p, m.currentCell(m.drawChar))
			m.dragging = false
			m.status = "Filled area."
		case toolSelect:
			m.clearSelection()
			m.previewSelection(p, p)
		default:
			m.previewShape(p)
		}
	case tea.MouseActionMotion:
		if !m.dragging {
			return m
		}
		switch m.tool {
		case toolBrush, toolEraser:
			for _, point := range linePoints(m.last, p) {
				m.applyAt(point)
			}
			m.last = p
		case toolSelect:
			m.previewSelection(m.start, p)
		default:
			m.previewShape(p)
		}
	}
	return m
}

func (m model) releaseMouse(p point) model {
	if !m.dragging {
		return m
	}
	m.dragging = false
	switch m.tool {
	case toolBrush, toolEraser:
		m.preview = nil
	case toolLine, toolRect, toolEllipse:
		m.pushHistory()
		m.commitShape(p)
		m.preview = nil
	case toolSelect:
		m.preview = nil
		bounds := rectFromPoints(m.start, p)
		if bounds.width > 0 && bounds.height > 0 {
			m.pushHistory()
			origin := point{x: bounds.x, y: bounds.y}
			m.selection = selectionState{active: true, origin: origin, original: origin, cells: m.canvas.Region(bounds)}
			m.canvas.ClearRegion(bounds)
			m.status = "Selection active. Move with arrows, enter commits, delete clears, esc cancels."
		}
	}
	return m
}

func (m *model) applyAt(p point) {
	if m.tool == toolEraser {
		m.canvas.Erase(p, m.brushSize)
		m.status = "Erasing."
		return
	}
	m.canvas.DrawBrushCell(p, m.brushSize, m.currentCell(m.drawChar))
	m.status = "Drawing."
}

func (m *model) previewShape(to point) {
	preview := m.canvas.Clone()
	m.drawShape(&preview, m.start, to)
	m.preview = &preview
}

func (m *model) commitShape(to point) {
	m.drawShape(&m.canvas, m.start, to)
	m.status = "Committed " + m.toolName() + "."
}

func (m *model) drawShape(c *canvas, from, to point) {
	switch m.tool {
	case toolLine:
		c.DrawLineCell(from, to, m.currentCell(m.drawChar))
	case toolRect:
		c.DrawRectCell(rectFromPoints(from, to), m.currentCell(m.drawChar))
	case toolEllipse:
		c.DrawEllipseCell(rectFromPoints(from, to), m.currentCell(m.drawChar))
	}
}

func (m *model) previewSelection(from, to point) {
	preview := m.canvas.Clone()
	preview.DrawRectCell(rectFromPoints(from, to), m.currentCell('+'))
	m.preview = &preview
}

func (m *model) handleSelectionKey(msg tea.KeyMsg) {
	switch msg.String() {
	case "up":
		m.selection.origin.y--
	case "down":
		m.selection.origin.y++
	case "left":
		m.selection.origin.x--
	case "right":
		m.selection.origin.x++
	case "delete", "backspace":
		m.clearSelection()
		m.status = "Selection deleted."
	case "enter":
		m.commitSelection()
		m.status = "Selection committed."
	case "esc":
		m.cancelSelection()
		m.status = "Selection cancelled."
	}
}

func (m *model) commitSelection() {
	if !m.selection.active {
		return
	}
	m.canvas.PasteRegion(m.selection.origin, m.selection.cells)
	m.clearSelection()
}

func (m *model) cancelSelection() {
	if !m.selection.active {
		return
	}
	m.canvas.PasteRegion(m.selection.original, m.selection.cells)
	m.clearSelection()
}

func (m *model) clearSelection() {
	m.selection = selectionState{}
}

func (m *model) pushHistory() {
	m.undo = append(m.undo, m.canvas.Clone())
	if len(m.undo) > 100 {
		m.undo = m.undo[1:]
	}
	m.redo = nil
}

func (m *model) undoCanvas() {
	if len(m.undo) == 0 {
		m.status = "Nothing to undo."
		return
	}
	m.redo = append(m.redo, m.canvas.Clone())
	m.canvas = m.undo[len(m.undo)-1]
	m.undo = m.undo[:len(m.undo)-1]
	m.clearSelection()
	m.status = "Undid last action."
}

func (m *model) redoCanvas() {
	if len(m.redo) == 0 {
		m.status = "Nothing to redo."
		return
	}
	m.undo = append(m.undo, m.canvas.Clone())
	m.canvas = m.redo[len(m.redo)-1]
	m.redo = m.redo[:len(m.redo)-1]
	m.status = "Redid action."
}

func colorIndexForKey(key string) (int, bool) {
	if len(key) != 1 {
		return 0, false
	}
	idx := int(key[0] - '1')
	return idx, idx >= 0 && idx < len(palette)
}

func (m model) currentCell(char rune) cell {
	if m.customHex != "" {
		return newHexCell(char, m.customHex)
	}
	return newCell(char, m.selectedColor)
}

func parseSize(value string) (int, int, error) {
	parts := strings.Split(value, "x")
	if len(parts) != 2 {
		return 0, 0, fmt.Errorf("size must look like WIDTHxHEIGHT")
	}
	width, err := strconv.Atoi(parts[0])
	if err != nil || width <= 0 {
		return 0, 0, fmt.Errorf("invalid width %q", parts[0])
	}
	height, err := strconv.Atoi(parts[1])
	if err != nil || height <= 0 {
		return 0, 0, fmt.Errorf("invalid height %q", parts[1])
	}
	return width, height, nil
}

func selectionWidth(cells [][]cell) int {
	if len(cells) == 0 {
		return 0
	}
	return len(cells[0])
}

func selectionHeight(cells [][]cell) int {
	return len(cells)
}

func saveDrawing(name string, c canvas) tea.Cmd {
	return func() tea.Msg {
		paths, err := saveDrawingFiles(name, c)
		return saveDoneMsg{paths: paths, err: err}
	}
}
