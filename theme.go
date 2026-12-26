package main

import (
	"fmt"
	"image/color"
	"math"
	"strings"
	"unicode/utf8"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

type theme struct {
	accent, accent2, ok, warn, bad, info, dim, text, border, track, onAccent, sel color.Color
	nerd                                                                          bool // iconos de Nerd Font
}

// frame es el estilo de un marco: degradado de a hasta b y barra de scroll.
type frame struct {
	a, b   color.Color
	top, n int
}

func flat(c color.Color) frame { return frame{a: c, b: c} }
func (t theme) glow() frame    { return frame{a: t.accent, b: t.accent2} }

func newTheme(dark, nerd bool) theme {
	ld := lipgloss.LightDark(dark)
	c := func(light, dark string) color.Color { return ld(lipgloss.Color(light), lipgloss.Color(dark)) }
	return theme{
		accent: c("#6D28D9", "#A78BFA"), accent2: c("#0E7490", "#22D3EE"),
		ok: c("#15803D", "#4ADE80"), warn: c("#B45309", "#FBBF24"), bad: c("#B91C1C", "#F87171"),
		info: c("#1D4ED8", "#60A5FA"), dim: c("#6B7280", "#8B93A7"), text: c("#111827", "#E5E7EB"),
		border: c("#C4C8D0", "#3F4657"), track: c("#D9DCE3", "#2C3242"), onAccent: c("#FFFFFF", "#14121F"),
		sel: c("#EDE9FE", "#2A2440"), nerd: nerd,
	}
}

func fg(c color.Color, s string) string { return lipgloss.NewStyle().Foreground(c).Render(s) }
func bold(c color.Color, s string) string {
	return lipgloss.NewStyle().Foreground(c).Bold(true).Render(s)
}

func (t theme) status(s status) color.Color {
	return map[status]color.Color{stRunning: t.accent2, stOK: t.ok, stPending: t.info, stWarn: t.warn, stFail: t.bad, stOff: t.dim}[s]
}

func (t theme) pill(bg color.Color, s string) string {
	st := lipgloss.NewStyle().Background(bg).Foreground(t.onAccent).Bold(true)
	if t.nerd {
		return fg(bg, "\ue0b6") + st.Render(s) + fg(bg, "\ue0b4")
	}
	return st.Render(" " + s + " ")
}

// gradient colorea cada letra entre los dos acentos.
func (t theme) gradient(s string) string {
	var b strings.Builder
	cols := lipgloss.Blend1D(max(2, utf8.RuneCountInString(s)), t.accent, t.accent2)
	for i, r := range []rune(s) {
		b.WriteString(bold(cols[i], string(r)))
	}
	return b.String()
}

// highlight pone fondo de selección a una línea que ya lleva colores.
func (t theme) highlight(s string, w int) string {
	r, g, b, _ := t.sel.RGBA()
	bg := fmt.Sprintf("\x1b[48;2;%d;%d;%dm", r>>8, g>>8, b>>8)
	return bg + strings.ReplaceAll(pad(s, w), "\x1b[m", "\x1b[m"+bg) + "\x1b[m"
}

func (t theme) bar(w int, frac float64, from, to color.Color) string {
	return t.shine(w, frac, from, to, -1)
}

// thin es una barra fina, para no cargar la vista.
func (t theme) thin(w int, frac float64, from, to color.Color, glint int) string {
	if w < 1 {
		return ""
	}
	n := int(max(0, min(1, frac))*float64(w) + 0.5)
	cols := lipgloss.Blend1D(max(2, w), from, to)
	var b strings.Builder
	for i := range w {
		if i < n {
			b.WriteString(fg(t.glinted(cols[i], i, w, glint), "━"))
		} else {
			b.WriteString(fg(t.track, "━"))
		}
	}
	return b.String()
}

// glinted aclara un color si el destello pasa por la celda i.
func (t theme) glinted(col color.Color, i, w, glint int) color.Color {
	if glint >= 0 {
		if d := math.Abs(float64(i - (glint*2)%(w+16) + 8)); d < 6 {
			return mix(col, t.text, 0.75*(1-d/6))
		}
	}
	return col
}

// shine dibuja una barra con degradado y precisión de octavos de celda.
// Si glint >= 0, un destello recorre la parte llena (glint es el fotograma).
func (t theme) shine(w int, frac float64, from, to color.Color, glint int) string {
	if w < 1 {
		return ""
	}
	frac = max(0, min(1, frac))
	eighths := int(frac*float64(w*8) + 0.5)
	cols := lipgloss.Blend1D(max(2, w), from, to)
	var b strings.Builder
	for i := range w {
		col := t.glinted(cols[i], i, w, glint)
		st := lipgloss.NewStyle().Foreground(col).Background(t.track)
		n := max(0, min(8, eighths-i*8))
		b.WriteString(st.Render(string([]rune(" ▏▎▍▌▋▊▉█")[n])))
	}
	return b.String()
}

func pad(s string, w int) string {
	if w <= 0 {
		return ""
	}
	s = ansi.Truncate(s, w, "…")
	return s + strings.Repeat(" ", max(0, w-ansi.StringWidth(s)))
}

// between coloca un texto a cada lado de una línea de ancho w.
func between(l, r string, w int) string {
	rw := ansi.StringWidth(r)
	if rw >= w {
		return pad(l, w)
	}
	return pad(l, w-rw) + r
}

// panel dibuja un marco de w×h exactos, con el título dentro del borde.
func (t theme) panel(title, right string, w, h int, f frame, lines []string) []string {
	if h < 2 || w < 6 {
		return nil
	}
	if title != "" {
		title = " " + ansi.Truncate(title, w-6, "…") + " "
	}
	cols := lipgloss.Blend1D(w, f.a, f.b)
	edge := func(x int, s string) string { // tramo horizontal con degradado
		if f.a == f.b {
			return fg(f.a, s)
		}
		var b strings.Builder
		for i, r := range []rune(s) {
			b.WriteString(fg(cols[min(x+i, w-1)], string(r)))
		}
		return b.String()
	}
	fill := w - 3 - ansi.StringWidth(title)
	if right != "" && ansi.StringWidth(right)+3 < fill {
		right = " " + right + " "
		fill -= ansi.StringWidth(right) + 1
		right += edge(w-2, "─")
	} else {
		right = ""
	}
	out := []string{edge(0, "╭─") + title + edge(2+ansi.StringWidth(title), strings.Repeat("─", max(0, fill))) + right + edge(w-1, "╮")}
	thumb, at := 0, 0
	if vis := h - 2; f.n > vis {
		thumb = max(1, vis*vis/f.n)
		at = f.top * (vis - thumb) / max(1, f.n-vis)
	}
	for i := range h - 2 {
		l := ""
		if i < len(lines) {
			l = lines[i]
		}
		side := edge(w-1, "│")
		if thumb > 0 && i >= min(at, h-2-thumb) && i < at+thumb {
			side = fg(f.b, "┃")
		}
		out = append(out, edge(0, "│")+" "+pad(l, w-4)+" "+side)
	}
	return append(out, edge(0, "╰"+strings.Repeat("─", w-2)+"╯"))
}

// beside une bloques de la misma altura.
func beside(blocks ...[]string) []string {
	out := make([]string, len(blocks[0]))
	for _, b := range blocks {
		for i := range out {
			if i < len(b) {
				out[i] += b[i]
			}
		}
	}
	return out
}

type column struct {
	value int
	label string
	color color.Color
}

// columns dibuja un gráfico de columnas; si no caben todas, enseña las últimas.
func (t theme) columns(cs []column, w, h int, grow float64) []string {
	const cw = 7
	if n := w / cw; len(cs) > n {
		cs = cs[len(cs)-n:]
	}
	top := 1
	for _, c := range cs {
		top = max(top, c.value)
	}
	rows := max(1, h-2)
	out := make([]string, rows+2)
	for _, c := range cs {
		eighths := int(float64(c.value*rows*8/top) * grow)
		if c.value > 0 {
			eighths = max(1, eighths)
		}
		filled := (eighths + 7) / 8
		for y := range rows + 1 { // la fila 0 es para el número de la columna más alta
			fromBottom := rows - y
			cell := strings.Repeat(" ", cw)
			switch {
			case fromBottom == filled:
				cell = " " + bold(t.text, center(itoa(c.value), cw-2)) + " "
			case fromBottom < filled:
				n := min(8, eighths-fromBottom*8)
				cell = " " + fg(mix(t.accent, c.color, float64(fromBottom+1)/float64(rows)), strings.Repeat(string([]rune(" ▁▂▃▄▅▆▇█")[n]), cw-2)) + " "
			}
			out[y] += cell
		}
		out[rows+1] += fg(t.dim, center(c.label, cw))
	}
	return out
}

func center(s string, w int) string {
	n := max(0, w-ansi.StringWidth(s))
	return pad(strings.Repeat(" ", n/2)+s, w)
}

func wrap(s string, w int) []string { return strings.Split(ansi.Wrap(s, max(1, w), ""), "\n") }

// clean quita colores y caracteres de control de textos ajenos (salidas, logs):
// no deben poder mover el cursor ni descuadrar el panel.
func clean(s string) string {
	s = strings.ReplaceAll(ansi.Strip(s), "\t", "  ")
	return strings.Map(func(r rune) rune {
		if r < 0x20 || (r >= 0x7f && r < 0xa0) {
			return -1
		}
		return r
	}, s)
}
