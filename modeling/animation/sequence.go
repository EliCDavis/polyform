package animation

import (
	"fmt"
	"math"
	"sort"
)

type Frame[T any] struct {
	time float64
	val  T
}

func NewFrame[T any](time float64, val T) Frame[T] {
	return Frame[T]{
		time: time,
		val:  val,
	}
}

func (s Frame[T]) Time() float64 {
	return s.time
}

func (s Frame[T]) Val() T {
	return s.val
}

func UniformFrames[T any](data []T, time float64) Frames[T] {
	if len(data) == 0 {
		return nil
	}

	if len(data) == 1 {
		return Frames[T]{NewFrame(0, data[0])}
	}

	frames := make(Frames[T], len(data))
	timeStep := time / float64(len(data)-1)
	for i, v := range data {
		frames[i] = NewFrame(timeStep*float64(i), v)
	}

	return frames
}

type Frames[T any] []Frame[T]

func Keyframes[T any](times []float64, values []T) (Frames[T], error) {
	if len(times) == 0 || len(times) != len(values) {
		return nil, fmt.Errorf("expected one value per key time and at least one key")
	}
	keys := make(Frames[T], len(times))
	for i, t := range times {
		keys[i] = NewFrame(t, values[i])
	}
	if err := keys.Validate(); err != nil {
		return nil, err
	}
	return keys, nil
}

func Bake[T any](duration float64, count int, at func(float64) T) (Frames[T], error) {
	if !(duration > 0) || math.IsInf(duration, 0) || count < 2 {
		return nil, fmt.Errorf("expected a positive duration and at least two samples")
	}
	keys := make(Frames[T], count)
	for i := range keys {
		t := duration * (float64(i) / float64(count-1))
		keys[i] = NewFrame(t, at(t))
	}
	return keys, nil
}

func (f Frames[T]) Validate() error {
	if len(f) == 0 {
		return fmt.Errorf("empty track")
	}
	for i, k := range f {
		if math.IsNaN(k.time) || math.IsInf(k.time, 0) || i > 0 && k.time <= f[i-1].time {
			return fmt.Errorf("expected strictly increasing finite times at key %d", i)
		}
	}
	return nil
}

func (f Frames[T]) Times() []float64 {
	times := make([]float64, len(f))
	for i, k := range f {
		times[i] = k.time
	}
	return times
}

func (f Frames[T]) Values() []T {
	values := make([]T, len(f))
	for i, k := range f {
		values[i] = k.val
	}
	return values
}

func (f Frames[T]) Map(change func(T) T) Frames[T] {
	out := make(Frames[T], len(f))
	for i, k := range f {
		out[i] = NewFrame(k.time, change(k.val))
	}
	return out
}

// Frames must be nonempty and in time order.
func (f Frames[T]) At(t float64, mix func(T, T, float64) T) T {
	i := sort.Search(len(f), func(i int) bool { return f[i].time >= t })
	if i == 0 {
		return f[0].val
	}
	if i == len(f) {
		return f[i-1].val
	}
	a, b := f[i-1], f[i]
	return mix(a.val, b.val, (t-a.time)/(b.time-a.time))
}
