package mcp

import (
	"fmt"
	"image"
	"image/color"
	"slices"
	"sort"
	"strings"

	"github.com/fogleman/fauxgl"
)

type RenderZFight struct {
	View   string `json:"view"`
	A      string `json:"a" jsonschema:"model path of one part"`
	B      string `json:"b" jsonschema:"model path of the part it fights with"`
	Pixels int    `json:"pixels" jsonschema:"pixels of this view where the two flicker"`
	X      int    `json:"x" jsonschema:"a pixel of the region, within this view's image"`
	Y      int    `json:"y"`
}

// Matches the editor preview's depth buffer: 24 bits, near span/1000, far span*100.
const (
	zFightULPs      = 4
	zFightMinPixels = 8
)

type zFightPair struct{ lo, hi uint32 }

type zFightRegion struct {
	pixels, sumX, sumY, anyX, anyY int
}

// Both id passes are needed: their winners differ exactly where two parts lie within the bias.
func zFighting(groups []drawGroup, width, height int, pose cameraPose, span float64) ([]bool, []RenderZFight) {
	ids := map[string]uint32{}
	var names []string
	order := make([]int, len(groups))
	groupID := make([]uint32, len(groups))
	for i, g := range groups {
		id, ok := ids[g.Path]
		if !ok {
			names = append(names, g.Path)
			id = uint32(len(names))
			ids[g.Path] = id
		}
		groupID[i] = id
		order[i] = i
	}
	if len(names) < 2 || span <= 0 {
		return nil, nil
	}
	sort.SliceStable(order, func(a, b int) bool { return groupID[order[a]] < groupID[order[b]] })

	matrix := viewMatrix(pose, width, height, span/1000, span*100)
	dc := fauxgl.NewContext(width, height)
	dc.AlphaBlend = false

	dc.WriteColor = false
	// A zero color is fauxgl's Discard, which would skip the depth write.
	dc.Shader = idShader{matrix: matrix, color: idColor(0)}
	for _, g := range groups {
		dc.DrawMesh(g.Mesh)
	}

	dc.WriteColor = true
	dc.WriteDepth = false
	dc.DepthBias = -zFightULPs / float64(1<<24)
	winners := func(sequence []int) []uint32 {
		dc.ClearColorBufferWith(fauxgl.Color{})
		for _, i := range sequence {
			dc.Shader = idShader{matrix: matrix, color: idColor(groupID[i])}
			dc.DrawMesh(groups[i].Mesh)
		}
		out := make([]uint32, width*height)
		for p := range out {
			px := dc.ColorBuffer.Pix[p*4 : p*4+3]
			out[p] = uint32(px[0])<<16 | uint32(px[1])<<8 | uint32(px[2])
		}
		return out
	}
	highest := winners(order)
	reversed := slices.Clone(order)
	slices.Reverse(reversed)
	lowest := winners(reversed)

	pairAt := func(x, y int) (zFightPair, bool) {
		if x < 0 || y < 0 || x >= width || y >= height {
			return zFightPair{}, false
		}
		p := y*width + x
		lo, hi := lowest[p], highest[p]
		if lo == 0 || hi == 0 || lo == hi {
			return zFightPair{}, false
		}
		return zFightPair{lo, hi}, true
	}

	core := make([]bool, width*height)
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			pair, ok := pairAt(x, y)
			if !ok {
				continue
			}
			interior := true
			for _, d := range [4][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
				if n, ok := pairAt(x+d[0], y+d[1]); !ok || n != pair {
					interior = false
					break
				}
			}
			core[y*width+x] = interior
		}
	}

	mask := make([]bool, width*height)
	regions := map[zFightPair]*zFightRegion{}
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			pair, ok := pairAt(x, y)
			if !ok {
				continue
			}
			near := false
			for dy := -1; dy <= 1 && !near; dy++ {
				for dx := -1; dx <= 1; dx++ {
					nx, ny := x+dx, y+dy
					if nx < 0 || ny < 0 || nx >= width || ny >= height || !core[ny*width+nx] {
						continue
					}
					if n, _ := pairAt(nx, ny); n == pair {
						near = true
						break
					}
				}
			}
			if !near {
				continue
			}
			mask[y*width+x] = true
			r := regions[pair]
			if r == nil {
				r = &zFightRegion{anyX: x, anyY: y}
				regions[pair] = r
			}
			r.pixels++
			r.sumX += x
			r.sumY += y
		}
	}

	var fights []RenderZFight
	for pair, r := range regions {
		if r.pixels < zFightMinPixels {
			continue
		}
		x, y := r.sumX/r.pixels, r.sumY/r.pixels
		if p, ok := pairAt(x, y); !ok || p != pair {
			x, y = r.anyX, r.anyY
		}
		fights = append(fights, RenderZFight{A: names[pair.lo-1], B: names[pair.hi-1], Pixels: r.pixels, X: x, Y: y})
	}
	sort.Slice(fights, func(i, j int) bool {
		if fights[i].Pixels != fights[j].Pixels {
			return fights[i].Pixels > fights[j].Pixels
		}
		return fights[i].A+fights[i].B < fights[j].A+fights[j].B
	})
	return mask, fights
}

// Truncating conversion to 8 bits would turn k/255 into k-1, so each channel
// sits half a step up.
func idColor(id uint32) fauxgl.Color {
	channel := func(v uint32) float64 { return (float64(v&0xff) + 0.5) / 255 }
	return fauxgl.Color{R: channel(id >> 16), G: channel(id >> 8), B: channel(id), A: 1}
}

type idShader struct {
	matrix fauxgl.Matrix
	color  fauxgl.Color
}

func (s idShader) Vertex(v fauxgl.Vertex) fauxgl.Vertex {
	v.Output = s.matrix.MulPositionW(v.Position)
	return v
}

func (s idShader) Fragment(fauxgl.Vertex) fauxgl.Color { return s.color }

var (
	zFightStripe = color.NRGBA{R: 255, G: 0, B: 255, A: 255}
	zFightGap    = color.NRGBA{R: 0, G: 0, B: 0, A: 255}
)

// Striped so it is not mistaken for showBackFaces' solid magenta.
func paintZFighting(img *image.NRGBA, mask []bool) {
	width := img.Bounds().Dx()
	for p, fighting := range mask {
		if !fighting {
			continue
		}
		x, y := p%width, p/width
		c := zFightGap
		if ((x+y)/3)%2 == 0 {
			c = zFightStripe
		}
		img.SetNRGBA(x, y, c)
	}
}

func sceneSpan(triangles []*fauxgl.Triangle) float64 {
	if len(triangles) == 0 {
		return 0
	}
	box := fauxgl.Box{Min: triangles[0].V1.Position, Max: triangles[0].V1.Position}
	for _, tri := range triangles {
		for _, p := range []fauxgl.Vector{tri.V1.Position, tri.V2.Position, tri.V3.Position} {
			box.Min, box.Max = box.Min.Min(p), box.Max.Max(p)
		}
	}
	return box.Size().Length()
}

func zFightWarning(view string, fights []RenderZFight) string {
	parts := make([]string, len(fights))
	for i, f := range fights {
		parts[i] = fmt.Sprintf("%s vs %s (%d px)", f.A, f.B, f.Pixels)
	}
	return fmt.Sprintf("%s: z-fighting, surfaces of different parts too close for a viewer's depth buffer to order, so they flicker: %s. Move one off the other or merge them; showZFighting stripes the pixels", view, strings.Join(parts, ", "))
}
