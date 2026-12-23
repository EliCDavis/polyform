package animation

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

func UniformFrames[T any](data []T, time float64) []Frame[T] {
	if len(data) == 0 {
		return nil
	}

	if len(data) == 1 {
		return []Frame[T]{NewFrame(0, data[0])}
	}

	frames := make([]Frame[T], len(data))
	timeStep := time / float64(len(data)-1)
	for i, v := range data {
		frames[i] = NewFrame(timeStep*float64(i), v)
	}

	return frames
}
