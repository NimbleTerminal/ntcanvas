package ntcanvasgrid

import (
	"image"
	"strings"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"
	"nimbleterminal.dev/ntcanvas/internal/cellstore"
)

// MaxGraphemeRunes bounds stored and rendered cluster complexity. Longer clusters
// are replaced wholesale with one U+FFFD cell, not split into multiple clusters.
const MaxGraphemeRunes = 16

const (
	asciiClusters      = " !\"#$%&'()*+,-./0123456789:;<=>?@ABCDEFGHIJKLMNOPQRSTUVWXYZ[\\]^_`abcdefghijklmnopqrstuvwxyz{|}~"
	replacementCluster = "\ufffd"

	staticLatin1Lo = 0x00a0
	staticLatin1Hi = 0x00ff

	// U+2500..U+28FF covers Box Drawing, Block Elements, Geometric Shapes,
	// Miscellaneous Symbols, Dingbats, Supplemental Arrows-A, and Braille Patterns.
	// Every rune in this range has a fixed 3-byte UTF-8 encoding starting with 0xE2.
	staticGlyphLo = 0x2500
	staticGlyphHi = 0x28ff

	// maxInternedClusters bounds per-grid interned strings outside the static tables.
	// When full, the map is cleared in place so bucket memory is reused without
	// unbounded growth on streaming inputs.
	maxInternedClusters = 4096
)

var (
	staticLatin1      string
	staticGlyphs      string
	staticGlyphWidths [staticGlyphHi - staticGlyphLo + 1]uint8
)

func init() {
	latin := make([]byte, (staticLatin1Hi-staticLatin1Lo+1)*2)
	for r := rune(staticLatin1Lo); r <= staticLatin1Hi; r++ {
		i := int(r-staticLatin1Lo) * 2
		utf8.EncodeRune(latin[i:i+2], r)
	}
	staticLatin1 = string(latin)

	glyphs := make([]byte, (staticGlyphHi-staticGlyphLo+1)*3)
	for r := rune(staticGlyphLo); r <= staticGlyphHi; r++ {
		idx := int(r - staticGlyphLo)
		i := idx * 3
		utf8.EncodeRune(glyphs[i:i+3], r)
	}
	staticGlyphs = string(glyphs)
	for r := rune(staticGlyphLo); r <= staticGlyphHi; r++ {
		if cellstore.PlainRune(r) != r {
			continue
		}
		idx := int(r - staticGlyphLo)
		s := staticGlyphs[idx*3 : idx*3+3]
		if c, w := ansi.FirstGraphemeCluster(s, ansi.GraphemeWidth); len(c) == 3 && w >= 1 && w <= 2 {
			staticGlyphWidths[idx] = uint8(w)
		}
	}
}

func boundedGrapheme(text string, width int) (string, int) {
	count := 0
	for range text {
		count++
		if count > MaxGraphemeRunes {
			return replacementCluster, 1
		}
	}
	return text, width
}

// GraphemeCell is a read-only snapshot returned by Cell. Width is 1 or 2 at a
// leading cell, 0 at a continuation. Empty cells have empty Text and Width 1.
// A continuation belongs to the preceding width-2 cell and shares its style.
type GraphemeCell struct {
	// Text contains the cluster at its leading cell; it is empty otherwise.
	Text string
	// Style controls terminal colors and attributes for the entire cluster.
	Style CellStyle
	// Width is 1 or 2 at a leading cell and 0 at a continuation.
	Width int
	// Continuation marks the second column of the preceding width-2 cluster.
	Continuation bool
}

// GraphemeGrid stores clusters in terminal columns, using Charm ANSI's grapheme/width rules.
// Terminals/fonts may differ. Joined emoji and combining sequences stay intact.
// Mutations never leave orphan continuations. Do not copy grid values or mutate
// from multiple goroutines. Stored cluster strings are owned by this grid.
type GraphemeGrid struct {
	cells  cellstore.Storage[GraphemeCell]
	intern map[string]string
	// Style is the default style for future writes, not existing cells.
	Style CellStyle
}

// NewGraphemeGrid allocates an uncapped grid measured in terminal columns.
// Negative dimensions clamp to zero; impossible allocation arithmetic panics with
// ErrInvalidSize. Use NewGraphemeGridChecked for externally supplied dimensions.
func NewGraphemeGrid(w, h int) *GraphemeGrid { g := &GraphemeGrid{}; g.Resize(w, h); return g }

// NewGraphemeGridChecked validates dimensions against limits before allocating.
func NewGraphemeGridChecked(w, h int, l SizeLimits) (*GraphemeGrid, error) {
	if err := ValidateSize(w, h, l); err != nil {
		return nil, err
	}
	return NewGraphemeGrid(w, h), nil
}

// Bounds returns the grid rectangle, with its origin at (0, 0).
func (g *GraphemeGrid) Bounds() image.Rectangle { return g.cells.Area }

// Resize preserves overlapping cells and clears any wide cluster cut by the
// new right edge. Negative dimensions clamp to zero; impossible allocation
// arithmetic panics with ErrInvalidSize.
func (g *GraphemeGrid) Resize(w, h int) {
	g.cells.Resize(w, h)
	// A width-2 lead truncated at the right boundary becomes an empty cell.
	if w = g.cells.Area.Dx(); w > 0 {
		for _, row := range g.cells.Content {
			if row[w-1].Width == 2 {
				row[w-1] = GraphemeCell{}
			}
		}
	}
}

// ResizeChecked validates dimensions before resizing. A rejected request
// leaves the grid unchanged.
func (g *GraphemeGrid) ResizeChecked(w, h int, l SizeLimits) error {
	if err := ValidateSize(w, h, l); err != nil {
		return err
	}
	g.Resize(w, h)
	return nil
}

// Clear resets every cell to empty content and a zero style, preserving dimensions
// and the default Style used for future writes.
func (g *GraphemeGrid) Clear() { g.cells.Clear() }

// Cell returns a read-only snapshot at p, or a zero value outside Bounds.
// Empty in-bounds cells have Width 1; continuations have Width 0.
func (g *GraphemeGrid) Cell(p Point) GraphemeCell {
	if !p.In(g.cells.Area) {
		return GraphemeCell{}
	}
	c := g.cells.Content[p.Y][p.X]
	if c.Text == "" && !c.Continuation {
		c.Width = 1
	}
	return c
}

func isPrintableASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < ' ' || s[i] > '~' {
			return false
		}
	}
	return true
}

func graphemeText(s string) string {
	if isPrintableASCII(s) {
		return s
	}
	// Keep joiners for grapheme shaping, while neutralizing other format/control
	// runes. Unlike rune-grid sanitation, this preserves joined emoji sequences.
	return strings.Map(func(r rune) rune {
		if r == '\u200d' || r == '\u200c' {
			return r
		}
		return cellstore.PlainRune(r)
	}, s)
}

func staticCluster(s string) (string, bool) {
	switch len(s) {
	case 0:
		return "", true
	case 1:
		b := s[0]
		if b >= ' ' && b <= '~' {
			return asciiClusters[b-' ' : b-' '+1], true
		}
	case 2:
		if r, n := utf8.DecodeRuneInString(s); n == 2 && r >= staticLatin1Lo && r <= staticLatin1Hi {
			i := int(r-staticLatin1Lo) * 2
			return staticLatin1[i : i+2], true
		}
	case 3:
		if s == replacementCluster {
			return replacementCluster, true
		}
		if s[0] == 0xe2 {
			if r, n := utf8.DecodeRuneInString(s); n == 3 && r >= staticGlyphLo && r <= staticGlyphHi {
				i := int(r-staticGlyphLo) * 3
				return staticGlyphs[i : i+3], true
			}
		}
	}
	return "", false
}

func (g *GraphemeGrid) ownCluster(s string) string {
	if owned, ok := staticCluster(s); ok {
		return owned
	}
	if owned, ok := g.intern[s]; ok {
		return owned
	}
	if g.intern == nil {
		g.intern = make(map[string]string, 64)
	} else if len(g.intern) >= maxInternedClusters {
		clear(g.intern)
	}
	owned := strings.Clone(s)
	g.intern[owned] = owned
	return owned
}

func singleCluster(text string) (cluster string, width int, owned, ok bool) {
	switch len(text) {
	case 0:
		return "", 0, false, false
	case 1:
		b := text[0]
		if b >= ' ' && b <= '~' {
			return asciiClusters[b-' ' : b-' '+1], 1, true, true
		}
		return replacementCluster, 1, true, true
	case 3:
		if text[0] == 0xe2 {
			if r, n := utf8.DecodeRuneInString(text); n == 3 && r >= staticGlyphLo && r <= staticGlyphHi {
				idx := int(r - staticGlyphLo)
				if w := int(staticGlyphWidths[idx]); w != 0 {
					return staticGlyphs[idx*3 : idx*3+3], w, true, true
				}
			}
		}
	}
	text = graphemeText(text)
	cluster, width = ansi.FirstGraphemeCluster(text, ansi.GraphemeWidth)
	if len(cluster) != len(text) {
		return "", 0, false, false
	}
	cluster, width = boundedGrapheme(cluster, width)
	if width < 1 || width > 2 {
		return "", 0, false, false
	}
	return cluster, width, false, true
}

func (g *GraphemeGrid) erase(p Point) {
	if !p.In(g.cells.Area) {
		return
	}
	row := g.cells.Content[p.Y]
	x := p.X
	if row[x].Continuation {
		x--
	}
	width := max(1, row[x].Width)
	for i := x; i < min(x+width, len(row)); i++ {
		row[i] = GraphemeCell{}
	}
}

func (g *GraphemeGrid) putOwned(p Point, owned string, width int, style CellStyle) bool {
	if !p.In(g.cells.Area) || width < 1 || width > 2 || width > g.cells.Area.Dx()-p.X {
		return false
	}
	for x := p.X; x < p.X+width; x++ {
		g.erase(Point{X: x, Y: p.Y})
	}
	g.cells.Content[p.Y][p.X] = GraphemeCell{Text: owned, Style: style, Width: width}
	if width == 2 {
		g.cells.Content[p.Y][p.X+1] = GraphemeCell{Style: style, Continuation: true}
	}
	return true
}

func (g *GraphemeGrid) put(p Point, text string, width int, style CellStyle) bool {
	if !p.In(g.cells.Area) || width < 1 || width > 2 || width > g.cells.Area.Dx()-p.X {
		return false
	}
	return g.putOwned(p, g.ownCluster(text), width, style)
}

// SetGrapheme writes exactly one sanitized, positive-width cluster. Invalid,
// multiple, zero-width or partially clipped clusters leave the grid unchanged.
// A cluster over MaxGraphemeRunes becomes a width-1 replacement character.
func (g *GraphemeGrid) SetGrapheme(p Point, text string, style CellStyle) bool {
	cluster, width, owned, ok := singleCluster(text)
	if !ok {
		return false
	}
	if owned {
		return g.putOwned(p, cluster, width, style)
	}
	return g.put(p, cluster, width, style)
}

// SetText advances by display columns. Partially clipped clusters are skipped;
// standalone zero-width clusters are discarded (never attached to old content).
// The result indicates a valid row. Controls become U+FFFD; joiners are retained.
// Clusters over MaxGraphemeRunes are replaced wholesale with U+FFFD.
func (g *GraphemeGrid) SetText(p Point, text string) bool {
	return g.SetTextWithStyle(p, text, g.Style)
}

// SetTextWithStyle is SetText with an explicit style. It returns false for an
// invalid row and true even when the text is fully clipped.
func (g *GraphemeGrid) SetTextWithStyle(p Point, text string, style CellStyle) bool {
	if p.Y < 0 || p.Y >= g.cells.Area.Dy() {
		return false
	}
	if p.X >= g.cells.Area.Dx() || (p.X < 0 && p.X <= -len(text)) {
		return true
	}
	text = graphemeText(text)
	for len(text) > 0 {
		if p.X >= g.cells.Area.Dx() {
			break
		}
		if b := text[0]; b >= ' ' && b <= '~' && (len(text) == 1 || (text[1] >= ' ' && text[1] <= '~')) {
			text = text[1:]
			g.putOwned(p, asciiClusters[b-' ':b-' '+1], 1, style)
			p.X++
			continue
		}
		cluster, width := ansi.FirstGraphemeCluster(text, ansi.GraphemeWidth)
		if len(cluster) == 0 {
			break
		}
		text = text[len(cluster):]
		cluster, width = boundedGrapheme(cluster, width)
		if width < 1 || width > 2 {
			continue
		}
		g.put(p, cluster, width, style)
		if p.X >= 0 && width >= g.cells.Area.Dx()-p.X {
			break
		}
		p.X += width
	}
	return true
}

// ClearRect clears every cluster touched by r, including its other half just
// outside r. This is necessary to preserve valid wide-character storage.
func (g *GraphemeGrid) ClearRect(r image.Rectangle) {
	r = r.Intersect(g.cells.Area)
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			g.erase(Point{X: x, Y: y})
		}
	}
}

// SetStyleRect replaces styles on entire clusters touched by r, including a
// cluster's other half outside r. Empty cells in r are styled as well.
func (g *GraphemeGrid) SetStyleRect(r image.Rectangle, s CellStyle) {
	r = r.Intersect(g.cells.Area)
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			lead := x
			if g.cells.Content[y][x].Continuation {
				lead--
			}
			n := max(1, g.cells.Content[y][lead].Width)
			for i := lead; i < lead+n; i++ {
				g.cells.Content[y][i].Style = s
			}
		}
	}
}

// CopyRect snapshots the clipped region. A source cluster cut by either clipping
// boundary becomes blank cells. Overwriting any destination half clears its
// entire old cluster, which may clear a cell just outside the destination area.
func (g *GraphemeGrid) CopyRect(dst Point, src *GraphemeGrid, r image.Rectangle) {
	sx, dx, w := cellstore.CopyAxis(dst.X, r.Min.X, r.Max.X, src.cells.Area.Dx(), g.cells.Area.Dx())
	sy, dy, h := cellstore.CopyAxis(dst.Y, r.Min.Y, r.Max.Y, src.cells.Area.Dy(), g.cells.Area.Dy())
	if w == 0 || h == 0 {
		return
	}
	cells := make([]GraphemeCell, w*h)
	for y := 0; y < h; y++ {
		copy(cells[y*w:(y+1)*w], src.cells.Content[sy+y][sx:sx+w])
	}
	g.ClearRect(image.Rect(dx, dy, dx+w, dy+h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := cells[y*w+x]
			p := Point{X: dx + x, Y: dy + y}
			if c.Continuation || c.Width == 2 && x+1 >= w {
				continue
			}
			if c.Text == "" {
				g.cells.Content[p.Y][p.X] = GraphemeCell{Style: c.Style}
				continue
			}
			g.putOwned(p, c.Text, c.Width, c.Style)
		}
	}
}

func renderGrowSize(rows [][]GraphemeCell, r image.Rectangle) int {
	n := r.Dy() - 1
	for y := r.Min.Y; y < r.Max.Y; y++ {
		row := rows[y][r.Min.X:r.Max.X]
		var prevStyle CellStyle
		for x := 0; x < len(row); x++ {
			c := &row[x]
			style, textLen, width := c.Style, max(1, len(c.Text)), max(1, c.Width)
			if c.Continuation || c.Width == 2 && x+1 >= len(row) {
				style, textLen, width = CellStyle{}, 1, 1
			}
			if style != prevStyle {
				n += 18
				if style.Foreground != 0 {
					n += 20
				}
				if style.Background != 0 {
					n += 20
				}
				prevStyle = style
			}
			n += textLen
			x += width - 1
		}
		if prevStyle != (CellStyle{}) {
			n += 4
		}
	}
	return n
}

// Render emits blanks for any cluster bisected by the requested rectangle.
// Standalone marks that join through ZWNJ render as U+FFFD per stored column;
// their stored text is unchanged.
func (g *GraphemeGrid) Render(r image.Rectangle) string {
	r = r.Intersect(g.cells.Area)
	if r.Empty() {
		return ""
	}
	var w runWriter
	w.Grow(renderGrowSize(g.cells.Content, r))
	for y := r.Min.Y; y < r.Max.Y; y++ {
		if y > r.Min.Y {
			w.WriteByte('\n')
		}
		previous := ""
		for x := r.Min.X; x < r.Max.X; x++ {
			c := g.cells.Content[y][x]
			text, style, width := c.Text, c.Style, max(1, c.Width)
			if c.Continuation || c.Width == 2 && x+1 >= r.Max.X {
				text, style, width = " ", CellStyle{}, 1
			}
			if text == "" {
				text = " "
			}
			if cellstore.AttachesAfterBoundary(text) {
				text = strings.Repeat(string(utf8.RuneError), width)
			}
			// Independently written regional indicators or trailing joiners can merge
			// when concatenated. ZWNJ preserves the explicit cell boundary without a
			// display column or terminal cursor command. SGR alone does not do this.
			// Sanitized single-byte ASCII cells cannot merge.
			if cellstore.NeedsGraphemeBoundary(previous, text) {
				w.WriteRune('\u200c')
			}
			w.cell(text, style)
			previous = text
			x += width - 1
		}
		w.reset()
	}
	return w.String()
}

// FillRect tiles one sanitized grapheme across r, clearing touched old clusters.
// An odd final column for a width-2 tile stays blank. Returns false for invalid
// clusters without changing the grid. As with ClearRect, boundary halves of old
// clusters outside r are cleared to preserve integrity.
func (g *GraphemeGrid) FillRect(r image.Rectangle, text string, style CellStyle) bool {
	cluster, width, owned, ok := singleCluster(text)
	if !ok {
		return false
	}
	r = r.Intersect(g.cells.Area)
	if r.Empty() {
		return true
	}
	g.ClearRect(r)
	if width > r.Dx() {
		return true
	}
	if !owned {
		cluster = g.ownCluster(cluster)
	}
	lead := GraphemeCell{Text: cluster, Style: style, Width: width}
	cont := GraphemeCell{Style: style, Continuation: true}
	for y := r.Min.Y; y < r.Max.Y; y++ {
		row := g.cells.Content[y]
		for x := r.Min.X; width <= r.Max.X-x; x += width {
			row[x] = lead
			if width == 2 {
				row[x+1] = cont
			}
		}
	}
	return true
}
