package ntcanvasgrid

import (
	"image"
	"strings"
	"testing"
)

var benchSink string

func BenchmarkGraphemeGridSetGrapheme(b *testing.B) {
	style := CellStyle{Foreground: IndexedColor(1)}
	boxRunes := [...]string{"┌", "─", "┐", "│", "┼", "└", "┴", "┘"}

	b.Run("ASCII", func(b *testing.B) {
		g := NewGraphemeGrid(80, 24)
		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			for y := range 24 {
				for x := range 80 {
					g.SetGrapheme(Point{X: x, Y: y}, "x", style)
				}
			}
		}
	})

	b.Run("BoxDrawing", func(b *testing.B) {
		g := NewGraphemeGrid(80, 24)
		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			for y := range 24 {
				for x := range 80 {
					g.SetGrapheme(Point{X: x, Y: y}, boxRunes[(x+y)&7], style)
				}
			}
		}
	})

	b.Run("Wide", func(b *testing.B) {
		g := NewGraphemeGrid(80, 24)
		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			for y := range 24 {
				for x := 0; x < 80; x += 2 {
					g.SetGrapheme(Point{X: x, Y: y}, "界", style)
				}
			}
		}
	})
}

func BenchmarkGraphemeGridFillRect(b *testing.B) {
	g := NewGraphemeGrid(80, 24)
	rect := image.Rect(4, 2, 76, 22) // 72x20 = 1,440 cells
	style := CellStyle{Background: IndexedColor(0)}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		g.FillRect(rect, " ", style)
	}
}

func BenchmarkGraphemeGridSetTextWithStyle(b *testing.B) {
	g := NewGraphemeGrid(80, 24)
	row := strings.Repeat("abcdefgh", 10)
	style := CellStyle{Foreground: IndexedColor(2)}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		g.SetTextWithStyle(Point{Y: 0}, row, style)
	}
}

func BenchmarkGraphemeGridSetLines(b *testing.B) {
	g := NewGraphemeGrid(80, 24)
	row := strings.Repeat("abcdefgh", 10)
	lines := make([]string, 24)
	for i := range lines {
		lines[i] = row
	}
	g.Style = CellStyle{Foreground: IndexedColor(2)}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		g.SetLines(lines)
	}
}

func BenchmarkGraphemeGridClear(b *testing.B) {
	g := NewGraphemeGrid(80, 24)
	g.Fill("x", CellStyle{Foreground: IndexedColor(1)})
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		g.Clear()
	}
}

func BenchmarkGraphemeGridResizeUnchanged(b *testing.B) {
	g := NewGraphemeGrid(80, 24)
	g.Fill("x", CellStyle{Foreground: IndexedColor(1)})
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		g.Resize(80, 24)
	}
}

func BenchmarkGraphemeGridRender(b *testing.B) {
	style := CellStyle{Foreground: IndexedColor(1)}
	boxRunes := [...]string{"┌", "─", "┐", "│", "┼", "└", "┴", "┘"}

	b.Run("ASCII", func(b *testing.B) {
		g := NewGraphemeGrid(80, 24)
		g.Fill("x", style)
		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			benchSink = g.Render(g.Bounds())
		}
	})

	b.Run("BoxDrawing", func(b *testing.B) {
		g := NewGraphemeGrid(80, 24)
		for y := range 24 {
			for x := range 80 {
				g.SetGrapheme(Point{X: x, Y: y}, boxRunes[(x+y)&7], style)
			}
		}
		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			benchSink = g.Render(g.Bounds())
		}
	})

	b.Run("Wide", func(b *testing.B) {
		g := NewGraphemeGrid(80, 24)
		g.Fill("界", style)
		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			benchSink = g.Render(g.Bounds())
		}
	})
}
