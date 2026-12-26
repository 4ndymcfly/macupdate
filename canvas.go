package main

import (
	"image/color"
	"math"
	"strings"

	"charm.land/lipgloss/v2"
)

// canvas dibuja con puntos braille: cada celda son 2×4 puntos cuadrados.
type canvas struct {
	w, h int
	bits []rune
	cols []color.Color
}

func newCanvas(w, h int) *canvas {
	w, h = max(w, 1), max(h, 1)
	return &canvas{w, h, make([]rune, w*h), make([]color.Color, w*h)}
}

func (c *canvas) dot(x, y int, col color.Color) {
	if x < 0 || y < 0 || x >= c.w*2 || y >= c.h*4 {
		return
	}
	i := y/4*c.w + x/2
	c.bits[i] |= [4][2]rune{{0x01, 0x08}, {0x02, 0x10}, {0x04, 0x20}, {0x40, 0x80}}[y%4][x%2]
	c.cols[i] = col
}

func (c *canvas) lines() []string {
	out := make([]string, c.h)
	for y := range out {
		var b strings.Builder
		for x := range c.w {
			if i := y*c.w + x; c.bits[i] == 0 {
				b.WriteByte(' ')
			} else {
				b.WriteString(fg(c.cols[i], string(0x2800+c.bits[i])))
			}
		}
		out[y] = b.String()
	}
	return out
}

// ring dibuja un anillo: la parte frac con degradado y el resto en gris.
func (t theme) ring(w, h int, frac float64, from, to color.Color) *canvas {
	c := newCanvas(w, h)
	cx, cy := float64(w)-0.5, float64(h)*2-0.5
	r := min(cx, cy)
	cols := lipgloss.Blend1D(64, from, to)
	for y := range h * 4 {
		for x := range w * 2 {
			dx, dy := float64(x)-cx, float64(y)-cy
			if d := math.Hypot(dx, dy); d > r || d < r*0.7 {
				continue
			}
			a := math.Atan2(dx, -dy) / (2 * math.Pi) // 0 arriba, sentido horario
			if a < 0 {
				a++
			}
			if a <= frac {
				c.dot(x, y, cols[int(a*63)])
			} else if (x+y)%2 == 0 {
				c.dot(x, y, t.border)
			}
		}
	}
	return c
}

// check dibuja una marca de verificación dentro del lienzo; p es cuánto de ella.
func (c *canvas) check(col color.Color, p float64) {
	r := min(float64(c.w), float64(c.h)*2)
	cx, cy := float64(c.w), float64(c.h)*2
	pts := [3][2]float64{{-0.36, 0.02}, {-0.1, 0.28}, {0.38, -0.26}}
	const steps = 120
	for i := range int(steps * p) {
		f, k := float64(i)/steps*3, 0 // el trazo largo mide el doble
		if f >= 1 {
			f, k = (f-1)/2, 1
		}
		x := cx + r*(pts[k][0]+(pts[k+1][0]-pts[k][0])*f)
		y := cy + r*(pts[k][1]+(pts[k+1][1]-pts[k][1])*f)
		for dx := range 3 {
			for dy := range 3 {
				c.dot(int(x)+dx-1, int(y)+dy-1, col)
			}
		}
	}
}

// area dibuja una curva rellena; enseña los últimos valores que quepan.
func (t theme) area(vals []float64, w, h int) []string {
	c := newCanvas(w, h)
	if n := w * 2; len(vals) > n {
		vals = vals[len(vals)-n:]
	}
	top := 1.0
	for _, v := range vals {
		top = max(top, v)
	}
	cols := lipgloss.Blend1D(max(2, h), t.accent2, t.accent)
	x0 := w*2 - len(vals)
	for i, v := range vals {
		n := int(v / top * float64(h*4-1))
		for k := 0; k <= n; k++ {
			y := h*4 - 1 - k
			if k == n || k == n-1 || (x0+i+y)%2 == 0 {
				c.dot(x0+i, y, cols[y/4])
			}
		}
	}
	return c.lines()
}

func mix(a, b color.Color, f float64) color.Color {
	r1, g1, b1, _ := a.RGBA()
	r2, g2, b2, _ := b.RGBA()
	m := func(x, y uint32) uint8 { return uint8((float64(x)*(1-f) + float64(y)*f) / 257) }
	return color.RGBA{m(r1, r2), m(g1, g2), m(b1, b2), 255}
}
