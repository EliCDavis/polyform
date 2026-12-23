package rig

import (
	"errors"
	"fmt"
	"math"
	"runtime"
	"sort"
	"sync"

	"github.com/EliCDavis/polyform/math/geometry"
	"github.com/EliCDavis/polyform/math/sample"
	"github.com/EliCDavis/polyform/modeling"
	"github.com/EliCDavis/vector/vector3"
)

const maxVoxels = 64_000_000

type GeodesicParams struct {
	VoxelSize     float64
	Stiffness     float64
	Inside        sample.Vec3ToFloat
	MaxInfluences int
}

type solidGrid struct {
	min   vector3.Float64
	size  float64
	dims  vector3.Int
	solid []bool
}

func (g solidGrid) cell(p vector3.Float64) vector3.Int {
	return p.Sub(g.min).DivByConstant(g.size).FloorToInt()
}

func (g solidGrid) index(c vector3.Int) int {
	return c.X() + g.dims.X()*(c.Y()+g.dims.Y()*c.Z())
}

func (g solidGrid) contains(c vector3.Int) bool {
	return c.X() >= 0 && c.Y() >= 0 && c.Z() >= 0 && c.X() < g.dims.X() && c.Y() < g.dims.Y() && c.Z() < g.dims.Z()
}

func (g solidGrid) center(x, y, z int) vector3.Float64 {
	return g.min.Add(vector3.New(float64(x)+0.5, float64(y)+0.5, float64(z)+0.5).Scale(g.size))
}

func (g solidGrid) fillFromField(inside sample.Vec3ToFloat) {
	var wg sync.WaitGroup
	for z := range g.dims.Z() {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for y := range g.dims.Y() {
				for x := range g.dims.X() {
					if inside(g.center(x, y, z)) <= 0 {
						g.solid[g.index(vector3.New(x, y, z))] = true
					}
				}
			}
		}()
	}
	wg.Wait()
}

func (g solidGrid) fillFromMesh(m modeling.Mesh) {
	positions := m.Float3Attribute(modeling.PositionAttribute)
	indices := m.Indices()
	crossings := make([][]float64, g.dims.Y()*g.dims.Z())

	// Rays run along +X through each column of cells. The offset keeps them
	// off the edges that triangles on a grid-aligned mesh share.
	offset := g.size * 1.3e-4
	column := func(v float64, origin float64) float64 { return (v-origin-offset)/g.size - 0.5 }

	for t := 0; t+2 < indices.Len(); t += 3 {
		a, b, c := positions.At(indices.At(t)), positions.At(indices.At(t+1)), positions.At(indices.At(t+2))
		minY := int(math.Ceil(column(math.Min(a.Y(), math.Min(b.Y(), c.Y())), g.min.Y())))
		maxY := int(math.Floor(column(math.Max(a.Y(), math.Max(b.Y(), c.Y())), g.min.Y())))
		minZ := int(math.Ceil(column(math.Min(a.Z(), math.Min(b.Z(), c.Z())), g.min.Z())))
		maxZ := int(math.Floor(column(math.Max(a.Z(), math.Max(b.Z(), c.Z())), g.min.Z())))

		area := (b.Y()-a.Y())*(c.Z()-a.Z()) - (c.Y()-a.Y())*(b.Z()-a.Z())
		if area == 0 {
			continue
		}
		for z := max(minZ, 0); z <= min(maxZ, g.dims.Z()-1); z++ {
			for y := max(minY, 0); y <= min(maxY, g.dims.Y()-1); y++ {
				py := g.min.Y() + (float64(y)+0.5)*g.size + offset
				pz := g.min.Z() + (float64(z)+0.5)*g.size + offset
				wb := ((py-a.Y())*(c.Z()-a.Z()) - (c.Y()-a.Y())*(pz-a.Z())) / area
				wc := ((b.Y()-a.Y())*(pz-a.Z()) - (py-a.Y())*(b.Z()-a.Z())) / area
				if wb < 0 || wc < 0 || wb+wc > 1 {
					continue
				}
				x := a.X() + wb*(b.X()-a.X()) + wc*(c.X()-a.X())
				crossings[y+g.dims.Y()*z] = append(crossings[y+g.dims.Y()*z], x)
			}
		}
	}

	for col, xs := range crossings {
		sort.Float64s(xs)
		y, z := col%g.dims.Y(), col/g.dims.Y()
		for i := 0; i+1 < len(xs); i += 2 {
			first := int(math.Ceil((xs[i]-g.min.X())/g.size - 0.5))
			last := int(math.Floor((xs[i+1]-g.min.X())/g.size - 0.5))
			for x := max(first, 0); x <= min(last, g.dims.X()-1); x++ {
				g.solid[g.index(vector3.New(x, y, z))] = true
			}
		}
	}
}

func (g solidGrid) boneCells(bone geometry.Line3D) []int {
	steps := int(math.Ceil(bone.Length()/(g.size*0.5))) + 1
	cells := make([]int, 0, steps+1)
	for i := 0; i <= steps; i++ {
		cell := g.cell(bone.AtTime(float64(i) / float64(steps)))
		if !g.contains(cell) {
			continue
		}
		index := g.index(cell)
		if len(cells) == 0 || cells[len(cells)-1] != index {
			cells = append(cells, index)
		}
	}
	return cells
}

type cellDistance struct {
	cell     int32
	distance float32
}

type cellQueue []cellDistance

func (q *cellQueue) push(item cellDistance) {
	*q = append(*q, item)
	h := *q
	i := len(h) - 1
	for i > 0 {
		parent := (i - 1) / 2
		if h[parent].distance <= h[i].distance {
			break
		}
		h[parent], h[i] = h[i], h[parent]
		i = parent
	}
}

func (q *cellQueue) pop() cellDistance {
	h := *q
	top := h[0]
	last := len(h) - 1
	h[0] = h[last]
	h = h[:last]
	i := 0
	for {
		smallest := i
		for _, child := range [2]int{2*i + 1, 2*i + 2} {
			if child < last && h[child].distance < h[smallest].distance {
				smallest = child
			}
		}
		if smallest == i {
			break
		}
		h[i], h[smallest] = h[smallest], h[i]
		i = smallest
	}
	*q = h
	return top
}

type geodesicSolver struct {
	grid     solidGrid
	distance []float32
	touched  []int32
	queue    cellQueue
}

func newGeodesicSolver(grid solidGrid) *geodesicSolver {
	distance := make([]float32, len(grid.solid))
	for i := range distance {
		distance[i] = float32(math.Inf(1))
	}
	return &geodesicSolver{grid: grid, distance: distance}
}

func (s *geodesicSolver) solve(sources []int) {
	inf := float32(math.Inf(1))
	for _, cell := range s.touched {
		s.distance[cell] = inf
	}
	s.touched = s.touched[:0]
	s.queue = s.queue[:0]

	for _, source := range sources {
		if s.distance[source] != 0 {
			s.distance[source] = 0
			s.touched = append(s.touched, int32(source))
			s.queue.push(cellDistance{cell: int32(source)})
		}
	}

	dims := s.grid.dims
	for len(s.queue) > 0 {
		current := s.queue.pop()
		if current.distance > s.distance[current.cell] {
			continue
		}
		cell := int(current.cell)
		x := cell % dims.X()
		y := (cell / dims.X()) % dims.Y()
		z := cell / (dims.X() * dims.Y())

		for dz := -1; dz <= 1; dz++ {
			for dy := -1; dy <= 1; dy++ {
				for dx := -1; dx <= 1; dx++ {
					next := vector3.New(x+dx, y+dy, z+dz)
					if (dx == 0 && dy == 0 && dz == 0) || !s.grid.contains(next) {
						continue
					}
					index := s.grid.index(next)
					if !s.grid.solid[index] {
						continue
					}
					step := float32(math.Sqrt(float64(dx*dx+dy*dy+dz*dz)) * s.grid.size)
					distance := current.distance + step
					if distance >= s.distance[index] {
						continue
					}
					if s.distance[index] == inf {
						s.touched = append(s.touched, int32(index))
					}
					s.distance[index] = distance
					s.queue.push(cellDistance{cell: int32(index), distance: distance})
				}
			}
		}
	}
}

func deforming(joints []Joint, parents []int) []bool {
	deforms := make([]bool, len(joints))
	for i, joint := range joints {
		deforms[i] = true
		if joint.Length != 0 || len(joint.Children) != 0 || parents[i] < 0 {
			continue
		}
		parent := joints[parents[i]]
		tip := parent.Bone().GetEndPoint()
		if parent.Length > 0 && tip.Distance(joint.Rest.Position()) <= 1e-6*(1+parent.Length) {
			deforms[i] = false
		}
	}
	return deforms
}

func boneDistance(joint Joint, p vector3.Float64) float64 {
	bone := joint.Bone()
	return bone.AtTime(bone.ClosestTimeOnLine(p)).Distance(p)
}

func falloff(joints []int, distances []float64, floor, power float64) []Influence {
	nearest := math.Inf(1)
	for _, distance := range distances {
		nearest = math.Min(nearest, distance)
	}
	influences := make([]Influence, 0, len(joints))
	for i, distance := range distances {
		weight := math.Pow((nearest+floor)/(distance+floor), power)
		if weight > 1e-3 {
			influences = append(influences, Influence{Joint: joints[i], Weight: weight})
		}
	}
	return influences
}

func stiffnessPower(stiffness float64) float64 {
	return 2 + 14*math.Max(0, math.Min(1, stiffness))
}

func BindGeodesic(m modeling.Mesh, skeleton Joint, p GeodesicParams) (modeling.Mesh, error) {
	if !m.HasFloat3Attribute(modeling.PositionAttribute) {
		return m, errors.New("mesh has no positions to bind")
	}
	if p.VoxelSize <= 0 {
		return m, errors.New("voxel size must be greater than 0")
	}

	joints, parents := skeleton.Flatten()
	deforms := deforming(joints, parents)
	positions := m.Float3Attribute(modeling.PositionAttribute)

	low := vector3.Fill(math.Inf(1))
	high := vector3.Fill(math.Inf(-1))
	for v := range positions.Len() {
		low = vector3.Min(low, positions.At(v))
		high = vector3.Max(high, positions.At(v))
	}
	for _, joint := range joints {
		bone := joint.Bone()
		low = vector3.Min(low, vector3.Min(bone.GetStartPoint(), bone.GetEndPoint()))
		high = vector3.Max(high, vector3.Max(bone.GetStartPoint(), bone.GetEndPoint()))
	}

	grid := solidGrid{min: low.Sub(vector3.Fill(p.VoxelSize)), size: p.VoxelSize}
	grid.dims = high.Sub(grid.min).DivByConstant(p.VoxelSize).CeilToInt().Add(vector3.Fill(2))
	cells := float64(grid.dims.X()) * float64(grid.dims.Y()) * float64(grid.dims.Z())
	if cells > maxVoxels {
		return m, fmt.Errorf("voxel size %g needs %.0f voxels, more than the %d allowed", p.VoxelSize, cells, maxVoxels)
	}
	grid.solid = make([]bool, int(cells))

	if p.Inside != nil {
		grid.fillFromField(p.Inside)
	} else {
		grid.fillFromMesh(m)
	}

	vertexCell := make([]int, positions.Len())
	for v := range vertexCell {
		vertexCell[v] = grid.index(grid.cell(positions.At(v)))
		grid.solid[vertexCell[v]] = true
	}

	sources := make([][]int, len(joints))
	for i, joint := range joints {
		if !deforms[i] {
			continue
		}
		sources[i] = grid.boneCells(joint.Bone())
		for _, cell := range sources[i] {
			grid.solid[cell] = true
		}
	}

	distances := make([][]float32, len(joints))
	workers := max(1, min(runtime.NumCPU(), len(joints), (512<<20)/(4*len(grid.solid)+1)))
	next := make(chan int)
	var wg sync.WaitGroup
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			solver := newGeodesicSolver(grid)
			for joint := range next {
				solver.solve(sources[joint])
				reached := make([]float32, len(vertexCell))
				for v, cell := range vertexCell {
					reached[v] = solver.distance[cell]
				}
				distances[joint] = reached
			}
		}()
	}
	for joint := range joints {
		if deforms[joint] {
			next <- joint
		}
	}
	close(next)
	wg.Wait()

	power := stiffnessPower(p.Stiffness)
	influences := make([][]Influence, positions.Len())
	for v := range influences {
		var reachedJoints []int
		var reached []float64
		for joint := range joints {
			if deforms[joint] && !math.IsInf(float64(distances[joint][v]), 1) {
				reachedJoints = append(reachedJoints, joint)
				reached = append(reached, float64(distances[joint][v]))
			}
		}
		if len(reached) == 0 {
			for joint := range joints {
				if deforms[joint] {
					reachedJoints = append(reachedJoints, joint)
					reached = append(reached, boneDistance(joints[joint], positions.At(v)))
				}
			}
		}
		influences[v] = falloff(reachedJoints, reached, p.VoxelSize, power)
	}

	return WriteSkin(m, influences, p.MaxInfluences), nil
}
