package rig

import (
	"errors"
	"fmt"
	"math"
	"runtime"
	"sync"

	"github.com/EliCDavis/polyform/math/geometry"
	"github.com/EliCDavis/polyform/math/sample"
	"github.com/EliCDavis/polyform/math/scalar"
	"github.com/EliCDavis/polyform/math/sdf"
	"github.com/EliCDavis/polyform/modeling"
	"github.com/EliCDavis/vector/vector3"
)

const maxVoxels = 64_000_000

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

func (g solidGrid) at(index int) vector3.Int {
	row := index / g.dims.X()
	return vector3.New(index%g.dims.X(), row%g.dims.Y(), row/g.dims.Y())
}

func (g solidGrid) center(c vector3.Int) vector3.Float64 {
	return g.min.Add(c.ToFloat64().Add(vector3.Fill(0.5)).Scale(g.size))
}

func (g solidGrid) fill(inside sample.Vec3ToFloat) {
	var wg sync.WaitGroup
	for z := range g.dims.Z() {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for y := range g.dims.Y() {
				for x := range g.dims.X() {
					cell := vector3.New(x, y, z)
					if inside(g.center(cell)) <= 0 {
						g.solid[g.index(cell)] = true
					}
				}
			}
		}()
	}
	wg.Wait()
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

func (g solidGrid) solver() *voxelSolver {
	distance := make([]float32, len(g.solid))
	for i := range distance {
		distance[i] = float32(math.Inf(1))
	}
	return &voxelSolver{grid: g, distance: distance}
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

type voxelSolver struct {
	grid     solidGrid
	distance []float32
	touched  []int32
	queue    cellQueue
}

func (s *voxelSolver) solve(sources []int) {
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

	for len(s.queue) > 0 {
		current := s.queue.pop()
		if current.distance > s.distance[current.cell] {
			continue
		}
		cell := s.grid.at(int(current.cell))

		for dz := -1; dz <= 1; dz++ {
			for dy := -1; dy <= 1; dy++ {
				for dx := -1; dx <= 1; dx++ {
					offset := vector3.New(dx, dy, dz)
					next := cell.Add(offset)
					if next == cell || !s.grid.contains(next) {
						continue
					}
					index := s.grid.index(next)
					if !s.grid.solid[index] {
						continue
					}
					distance := current.distance + float32(offset.Length()*s.grid.size)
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

type jointDistance struct {
	joint    int
	distance float64
}

type jointDistances []jointDistance

func (d jointDistances) influences(floor, power float64) Influences {
	nearest := math.Inf(1)
	for _, reached := range d {
		nearest = math.Min(nearest, reached.distance)
	}
	influences := make(Influences, 0, len(d))
	for _, reached := range d {
		weight := math.Pow((nearest+floor)/(reached.distance+floor), power)
		if weight > 1e-3 {
			influences = append(influences, Influence{Joint: reached.joint, Weight: weight})
		}
	}
	return influences
}

type VoxelBinder struct {
	VoxelSize     float64
	Stiffness     float64
	Inside        sample.Vec3ToFloat
	MaxInfluences int
}

func (p VoxelBinder) Bind(m modeling.Mesh, skeleton Joint) (modeling.Mesh, error) {
	if !m.HasFloat3Attribute(modeling.PositionAttribute) || m.Float3Attribute(modeling.PositionAttribute).Len() == 0 {
		return m, errors.New("mesh has no positions to bind")
	}
	if p.VoxelSize <= 0 {
		return m, errors.New("voxel size must be greater than 0")
	}

	joints, _ := skeleton.Flatten()
	deforms := skeleton.deforming()
	positions := m.Float3Attribute(modeling.PositionAttribute)

	bounds := m.BoundingBox(modeling.PositionAttribute)
	for _, joint := range joints {
		bone := joint.Bone()
		bounds.EncapsulatePoint(bone.GetStartPoint())
		bounds.EncapsulatePoint(bone.GetEndPoint())
	}

	grid := solidGrid{min: bounds.Min().Sub(vector3.Fill(p.VoxelSize)), size: p.VoxelSize}
	grid.dims = bounds.Max().Sub(grid.min).DivByConstant(p.VoxelSize).CeilToInt().Add(vector3.Fill(2))
	cells := float64(grid.dims.X()) * float64(grid.dims.Y()) * float64(grid.dims.Z())
	if cells > maxVoxels {
		return m, fmt.Errorf("voxel size %g needs %.0f voxels, more than the %d allowed", p.VoxelSize, cells, maxVoxels)
	}
	grid.solid = make([]bool, int(cells))

	inside := p.Inside
	if inside == nil {
		var err error
		if inside, err = sdf.Mesh(m); err != nil {
			return m, err
		}
	}
	grid.fill(inside)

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
			solver := grid.solver()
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

	power := 2 + 14*scalar.Clamp(p.Stiffness, 0, 1)
	skin := make(Skin, positions.Len())
	for v := range skin {
		var reached jointDistances
		for joint := range joints {
			if deforms[joint] && !math.IsInf(float64(distances[joint][v]), 1) {
				reached = append(reached, jointDistance{joint, float64(distances[joint][v])})
			}
		}
		if len(reached) == 0 {
			for joint := range joints {
				if deforms[joint] {
					reached = append(reached, jointDistance{joint, joints[joint].boneDistance(positions.At(v))})
				}
			}
		}
		skin[v] = reached.influences(p.VoxelSize, power)
	}

	return skin.Write(m, p.MaxInfluences), nil
}
