package ntcanvasgrid

import (
	"bytes"
	"image"
	"runtime"
	"strings"
	"testing"
	"unicode/utf8"
	"unsafe"
	"weak"

	"github.com/charmbracelet/x/ansi"
)

func assertClusters(t *testing.T, g *GraphemeGrid) {
	t.Helper()
	for y := 0; y < g.cells.Area.Dy(); y++ {
		for x := 0; x < g.cells.Area.Dx(); x++ {
			c := g.Cell(Point{X: x, Y: y})
			if c.Continuation {
				if x == 0 {
					t.Fatal("orphan at left edge")
				}
				p := g.Cell(Point{X: x - 1, Y: y})
				if p.Width != 2 || p.Continuation || p.Style != c.Style {
					t.Fatal("orphan", x, y)
				}
			} else if c.Text != "" {
				if utf8.RuneCountInString(c.Text) > MaxGraphemeRunes {
					t.Fatal("oversized cluster")
				}
				if ansi.StringWidth(c.Text) != c.Width {
					t.Fatal("width", c)
				}
				if c.Width == 2 && (x+1 >= g.cells.Area.Dx() || !g.Cell(Point{X: x + 1, Y: y}).Continuation) {
					t.Fatal("missing continuation", x, y)
				}
			}
		}
	}
	if !g.Bounds().Empty() {
		for _, row := range strings.Split(g.Render(g.Bounds()), "\n") {
			if ansi.StringWidth(row) != g.cells.Area.Dx() {
				t.Fatalf("render width: %q", row)
			}
		}
	}
}

func TestGraphemeText(t *testing.T) {
	g := NewGraphemeGrid(12, 1)
	g.SetText(Point{}, "Ae\u0301界👩‍💻🇺🇸Z")
	for _, tc := range []struct {
		x     int
		text  string
		width int
	}{{0, "A", 1}, {1, "e\u0301", 1}, {2, "界", 2}, {4, "👩‍💻", 2}, {6, "🇺🇸", 2}, {8, "Z", 1}} {
		c := g.Cell(Point{X: tc.x})
		if c.Text != tc.text || c.Width != tc.width {
			t.Fatal(tc, c)
		}
	}
	assertClusters(t, g)
	if g.SetGrapheme(Point{}, "ab", CellStyle{}) || g.SetGrapheme(Point{}, "\u0301", CellStyle{}) || g.SetGrapheme(Point{X: 11}, "界", CellStyle{}) {
		t.Fatal("invalid cluster accepted")
	}
	g.Clear()
	g.SetText(Point{X: -1}, "界ab")
	if g.Render(g.Bounds()) != " ab         " {
		t.Fatalf("left clipping %q", g.Render(g.Bounds()))
	}
	g.Clear()
	g.SetText(Point{}, "\u0301a\x1b\u202e\n")
	if !strings.HasPrefix(g.Render(g.Bounds()), "a���") {
		t.Fatal(g.Render(g.Bounds()))
	}
	g.Clear()
	g.SetText(Point{}, "界Z")
	if g.Render(image.Rect(1, 0, 3, 1)) != " Z" || g.Render(image.Rect(0, 0, 1, 1)) != " " {
		t.Fatal("partial render")
	}
}
func TestGraphemeOverwriteResizeAndStyle(t *testing.T) {
	g := NewGraphemeGrid(5, 1)
	g.SetText(Point{}, "界語x")
	g.SetText(Point{X: 1}, "A") // overwrites a continuation, clearing the old lead
	if g.Render(g.Bounds()) != " A語x" {
		t.Fatal(g.Render(g.Bounds()))
	}
	g.SetText(Point{X: 1}, "界") // clears both cells of the overlapped next cluster
	if g.Render(g.Bounds()) != " 界 x" {
		t.Fatal(g.Render(g.Bounds()))
	}
	s := CellStyle{Foreground: IndexedColor(1)}
	g.SetStyleRect(image.Rect(2, 0, 3, 1), s)
	if g.Cell(Point{X: 1}).Style != s || g.Cell(Point{X: 2}).Style != s {
		t.Fatal("half style")
	}
	g.Resize(2, 1)
	if g.Render(g.Bounds()) != "  " {
		t.Fatal("truncated cluster", g.Render(g.Bounds()))
	}
	g.Resize(5, 1)
	g.SetText(Point{}, "界語x")
	g.ClearRect(image.Rect(1, 0, 3, 1))
	if g.Render(g.Bounds()) != "    x" {
		t.Fatal("clear partial clusters")
	}
	g.FillRect(g.Bounds(), "界", CellStyle{})
	if g.Render(g.Bounds()) != "界界 " {
		t.Fatal("tile", g.Render(g.Bounds()))
	}
	if g.FillRect(g.Bounds(), "ab", CellStyle{}) {
		t.Fatal("invalid fill")
	}
	assertClusters(t, g)
}
func TestGraphemeCopy(t *testing.T) {
	for _, tc := range []struct {
		dst  int
		src  image.Rectangle
		want string
	}{
		{1, image.Rect(0, 0, 4, 1), " 界語 "},
		{0, image.Rect(1, 0, 4, 1), " 語 x "},
		{0, image.Rect(0, 0, 3, 1), "界  x "},
		{-1, image.Rect(0, 0, 4, 1), " 語 x "},
	} {
		g := NewGraphemeGrid(6, 1)
		g.SetText(Point{}, "界語x")
		g.CopyRect(Point{X: tc.dst}, g, tc.src)
		if got := g.Render(g.Bounds()); got != tc.want {
			t.Fatalf("%+v got %q", tc, got)
		}
		assertClusters(t, g)
	}
}
func FuzzGraphemeMutations(f *testing.F) {
	for _, s := range []string{"\u17c70", "\u1a55", "\u1929", "\U000114bb", "界語x", "e\u0301👩‍💻", "\x1b[2J", "🇺🇸", "a" + strings.Repeat("\u0301", 17)} {
		f.Add(s, uint8(1), uint8(4))
	}
	f.Fuzz(func(t *testing.T, s string, a, b uint8) {
		if len(s) > 1024 {
			t.Skip()
		}
		g := NewGraphemeGrid(8, 2)
		g.SetText(Point{}, s)
		assertClusters(t, g)
		x, y := int(a%10)-1, int(b%10)-1
		g.CopyRect(Point{X: x, Y: 1}, g, image.Rect(y, 0, 7, 1))
		assertClusters(t, g)
		g.SetStyleRect(image.Rect(x, 0, 7, 2), CellStyle{Attributes: Bold})
		assertClusters(t, g)
		g.SetText(Point{X: y}, "界")
		assertClusters(t, g)
		g.ClearRect(image.Rect(x, 0, 6, 1))
		assertClusters(t, g)
		for _, shift := range []func(){g.ShiftLeft, g.ShiftRight, g.ShiftUp, g.ShiftDown} {
			shift()
			assertClusters(t, g)
		}
		g.Resize(int(a%9), int(b%3))
		assertClusters(t, g)
	})
}

func TestIndependentClustersDoNotMergeOnRender(t *testing.T) {
	for _, pair := range [][2]string{{"🇺", "🇸"}, {"👩‍", "💻"}, {"🇺", "🇸🇨"}} {
		g := NewGraphemeGrid(8, 1)
		g.SetText(Point{}, pair[0])
		g.SetText(Point{X: 2}, pair[1])
		if !strings.Contains(g.Render(g.Bounds()), "\u200c") {
			t.Fatal("missing cluster boundary")
		}
		assertClusters(t, g)
	}
}

//go:noinline
func writeSubstringsFromLargeString(g *GraphemeGrid) weak.Pointer[byte] {
	chunk := "A─界e\u0301👩‍💻"
	buf := bytes.Repeat([]byte(chunk), (1<<20)/len(chunk)+1)
	large := string(buf)
	wp := weak.Make(unsafe.StringData(large))

	style := CellStyle{Foreground: IndexedColor(2)}
	// Substrings sliced directly out of large:
	// "A" (0:1), "─" (1:4), "界" (4:7), "e\u0301" (7:10), "👩‍💻" (10:21).
	if !g.SetGrapheme(Point{X: 0, Y: 0}, large[0:1], style) ||
		!g.SetGrapheme(Point{X: 1, Y: 0}, large[1:4], style) ||
		!g.SetGrapheme(Point{X: 2, Y: 0}, large[4:7], style) ||
		!g.SetGrapheme(Point{X: 4, Y: 0}, large[7:10], style) ||
		!g.SetGrapheme(Point{X: 5, Y: 0}, large[10:21], style) {
		panic("SetGrapheme rejected valid substring cluster")
	}
	if !g.FillRect(image.Rect(0, 1, 4, 2), large[7:10], style) {
		panic("FillRect rejected valid substring cluster")
	}
	if !g.SetTextWithStyle(Point{X: 0, Y: 2}, large[:len(chunk)*2], style) {
		panic("SetTextWithStyle rejected valid row")
	}
	return wp
}

func TestGraphemeGridDoesNotPinSourceString(t *testing.T) {
	g := NewGraphemeGrid(16, 3)
	wp := writeSubstringsFromLargeString(g)
	for range 5 {
		runtime.GC()
		if wp.Value() == nil {
			break
		}
	}
	if wp.Value() != nil {
		t.Fatal("grid retained backing array of large source string")
	}
	if g.Cell(Point{X: 0, Y: 0}).Text != "A" ||
		g.Cell(Point{X: 1, Y: 0}).Text != "─" ||
		g.Cell(Point{X: 2, Y: 0}).Text != "界" ||
		g.Cell(Point{X: 4, Y: 0}).Text != "e\u0301" ||
		g.Cell(Point{X: 5, Y: 0}).Text != "👩‍💻" {
		t.Fatal("unexpected cell contents after GC")
	}
	assertClusters(t, g)
	runtime.KeepAlive(g)
}

func TestGraphemeGridWriteAllocsSteadyState(t *testing.T) {
	if raceEnabled {
		t.Skip("skipping allocation counts under race detector")
	}

	style := CellStyle{Foreground: IndexedColor(3), Background: IndexedColor(0)}
	bgStyle := CellStyle{Background: IndexedColor(0)}
	boxRunes := [...]string{"┌", "─", "┐", "│", "┼", "└", "┴", "┘", "█", "●", "✅", "⣿"}
	rowASCII := strings.Repeat("abcdefgh", 10)
	rowMixed := strings.Repeat("A─界e\u0301👩‍💻", 8)
	lines := []string{rowASCII, rowMixed, "plain line", "┌──────┐"}
	oversized := "a" + strings.Repeat("\u0301", MaxGraphemeRunes)

	t.Run("SetGrapheme/ASCII", func(t *testing.T) {
		g := NewGraphemeGrid(16, 4)
		n := testing.AllocsPerRun(20, func() {
			for y := range 4 {
				for x := range 16 {
					if !g.SetGrapheme(Point{X: x, Y: y}, "x", style) {
						t.Fatal("SetGrapheme ASCII failed")
					}
				}
			}
		})
		if n != 0 {
			t.Fatalf("SetGrapheme ASCII allocated %g times per run, want 0", n)
		}
		assertClusters(t, g)
	})

	t.Run("SetGrapheme/StaticGlyphs", func(t *testing.T) {
		g := NewGraphemeGrid(16, 4)
		n := testing.AllocsPerRun(20, func() {
			g.Clear()
			for y := range 4 {
				for x := 0; x < 14; x += 2 {
					if !g.SetGrapheme(Point{X: x, Y: y}, boxRunes[(x+y)%len(boxRunes)], style) {
						t.Fatal("SetGrapheme static glyph failed")
					}
				}
			}
			if !g.SetGrapheme(Point{X: 14, Y: 0}, "·", style) ||
				!g.SetGrapheme(Point{X: 15, Y: 0}, "\n", style) ||
				!g.SetGrapheme(Point{X: 14, Y: 1}, oversized, style) {
				t.Fatal("SetGrapheme Latin-1/control/oversized failed")
			}
		})
		if n != 0 {
			t.Fatalf("SetGrapheme static glyphs allocated %g times per run, want 0", n)
		}
		if g.Cell(Point{X: 15, Y: 0}).Text != "\ufffd" || g.Cell(Point{X: 14, Y: 1}).Text != "\ufffd" {
			t.Fatal("control or oversized cluster was not sanitized to U+FFFD")
		}
		assertClusters(t, g)
	})

	t.Run("SetGrapheme/WideAndMultiRune", func(t *testing.T) {
		g := NewGraphemeGrid(16, 4)
		clusters := [...]string{"界", "語", "e\u0301", "👩‍💻", "🇺🇸", "←"}
		n := testing.AllocsPerRun(20, func() {
			g.FillRect(g.Bounds(), " ", bgStyle)
			x := 0
			for _, c := range clusters {
				if !g.SetGrapheme(Point{X: x, Y: 1}, c, style) {
					t.Fatalf("SetGrapheme(%q) failed at x=%d", c, x)
				}
				x += g.Cell(Point{X: x, Y: 1}).Width
			}
		})
		if n != 0 {
			t.Fatalf("SetGrapheme wide/multi-rune allocated %g times per run, want 0", n)
		}
		assertClusters(t, g)
	})

	t.Run("FillRect", func(t *testing.T) {
		g := NewGraphemeGrid(40, 12)
		rect := image.Rect(2, 1, 38, 11)
		for _, fill := range []string{" ", "─", "界", "e\u0301"} {
			n := testing.AllocsPerRun(20, func() {
				if !g.FillRect(rect, fill, bgStyle) {
					t.Fatalf("FillRect(%q) failed", fill)
				}
			})
			if n != 0 {
				t.Fatalf("FillRect(%q) allocated %g times per run, want 0", fill, n)
			}
			assertClusters(t, g)
		}
	})

	t.Run("SetTextAndSetLines", func(t *testing.T) {
		g := NewGraphemeGrid(80, 6)
		n := testing.AllocsPerRun(20, func() {
			g.Clear()
			if !g.SetTextWithStyle(Point{Y: 0}, rowASCII, style) ||
				!g.SetText(Point{Y: 1}, rowMixed) {
				t.Fatal("SetText failed")
			}
			g.SetLinesWithStyle(lines, style)
		})
		if n != 0 {
			t.Fatalf("SetText/SetLines allocated %g times per run, want 0", n)
		}
		assertClusters(t, g)
	})

	t.Run("CopyRectDoesNotClonePerCell", func(t *testing.T) {
		src := NewGraphemeGrid(8, 2)
		src.SetText(Point{Y: 0}, "A─界e\u0301Z")
		dst := NewGraphemeGrid(8, 2)
		n := testing.AllocsPerRun(20, func() {
			dst.CopyRect(Point{}, src, src.Bounds())
		})
		// CopyRect allocates its temporary cell snapshot slice once, with zero per-cell string clones.
		if n != 1 {
			t.Fatalf("CopyRect allocated %g times per run, want 1", n)
		}
		assertClusters(t, dst)
	})
}

func TestStaticAndInternedClusterInvariants(t *testing.T) {
	// Verify every 1-byte string through singleCluster matches graphemeText + FirstGraphemeCluster.
	for i := range 256 {
		in := string([]byte{byte(i)})
		gotCluster, gotWidth, _, gotOK := singleCluster(in)
		san := graphemeText(in)
		wantCluster, wantWidth := ansi.FirstGraphemeCluster(san, ansi.GraphemeWidth)
		wantCluster, wantWidth = boundedGrapheme(wantCluster, wantWidth)
		wantOK := len(wantCluster) == len(san) && wantWidth >= 1 && wantWidth <= 2
		if gotOK != wantOK || (gotOK && (gotCluster != wantCluster || gotWidth != wantWidth)) {
			t.Fatalf("byte %#02x: got (%q, %d, %v), want (%q, %d, %v)", i, gotCluster, gotWidth, gotOK, wantCluster, wantWidth, wantOK)
		}
	}

	// Verify every printable ASCII pair splits at byte 1 under FirstGraphemeCluster.
	for a := byte(' '); a <= '~'; a++ {
		for b := byte(' '); b <= '~'; b++ {
			pair := string([]byte{a, b})
			c, w := ansi.FirstGraphemeCluster(pair, ansi.GraphemeWidth)
			if c != pair[:1] || w != 1 {
				t.Fatalf("ASCII pair %q: FirstGraphemeCluster=(%q, %d)", pair, c, w)
			}
		}
	}

	// Verify every rune in the static tables round-trips identically through staticCluster and singleCluster.
	for _, rng := range [][2]rune{{' ', '~'}, {staticLatin1Lo, staticLatin1Hi}, {staticGlyphLo, staticGlyphHi}, {utf8.RuneError, utf8.RuneError}} {
		for r := rng[0]; r <= rng[1]; r++ {
			want := string(r)
			got, ok := staticCluster(want)
			if !ok || got != want {
				t.Fatalf("rune %U: staticCluster(%q)=(%q, %v)", r, want, got, ok)
			}
			gotCluster, gotWidth, _, gotOK := singleCluster(want)
			san := graphemeText(want)
			wantCluster, wantWidth := ansi.FirstGraphemeCluster(san, ansi.GraphemeWidth)
			wantCluster, wantWidth = boundedGrapheme(wantCluster, wantWidth)
			wantOK := len(wantCluster) == len(san) && wantWidth >= 1 && wantWidth <= 2
			if gotOK != wantOK || (gotOK && (gotCluster != wantCluster || gotWidth != wantWidth)) {
				t.Fatalf("rune %U: singleCluster=(%q, %d, %v), want (%q, %d, %v)", r, gotCluster, gotWidth, gotOK, wantCluster, wantWidth, wantOK)
			}
		}
	}

	// Verify bounded per-grid intern table never exceeds maxInternedClusters and recovers zero-alloc steady state.
	g := NewGraphemeGrid(8, 2)
	for r := rune(0x4e00); r < 0x4e00+maxInternedClusters+500; r++ {
		if !g.SetGrapheme(Point{}, string(r), CellStyle{}) {
			t.Fatalf("SetGrapheme(%U) failed", r)
		}
		if len(g.intern) > maxInternedClusters {
			t.Fatalf("intern table grew to %d > %d", len(g.intern), maxInternedClusters)
		}
	}
	if !raceEnabled {
		n := testing.AllocsPerRun(20, func() {
			g.SetGrapheme(Point{X: 0}, "界", CellStyle{})
			g.SetGrapheme(Point{X: 2}, "語", CellStyle{})
			g.SetGrapheme(Point{X: 4}, "e\u0301", CellStyle{})
		})
		if n != 0 {
			t.Fatalf("post-eviction steady state allocated %g times, want 0", n)
		}
	}
	assertClusters(t, g)
}

func TestGraphemeGridRenderSingleAlloc(t *testing.T) {
	if raceEnabled {
		t.Skip("skipping allocation counts under race detector")
	}

	style := CellStyle{Foreground: IndexedColor(1)}
	boxRunes := [...]string{"┌", "─", "┐", "│", "┼", "└", "┴", "┘"}

	asciiGrid := NewGraphemeGrid(80, 24)
	asciiGrid.Fill("x", style)

	boxGrid := NewGraphemeGrid(80, 24)
	for y := range 24 {
		for x := range 80 {
			boxGrid.SetGrapheme(Point{X: x, Y: y}, boxRunes[(x+y)&7], style)
		}
	}

	wideGrid := NewGraphemeGrid(80, 24)
	wideGrid.Fill("界", style)

	for _, tc := range []struct {
		name string
		grid *GraphemeGrid
	}{
		{"ASCII", asciiGrid},
		{"BoxDrawing", boxGrid},
		{"Wide", wideGrid},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out string
			n := testing.AllocsPerRun(20, func() {
				out = tc.grid.Render(tc.grid.Bounds())
			})
			if out == "" || n != 1 {
				t.Fatalf("Render(%s) allocated %g times per run, want 1", tc.name, n)
			}
			assertClusters(t, tc.grid)
		})
	}
}
