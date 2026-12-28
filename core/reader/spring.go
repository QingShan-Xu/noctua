package reader

import "math"

// Spring is a unit-mass damped oscillator. Time is measured in seconds,
// velocity in units per second. Position and Target can also be pixel values.
type Spring struct {
	Position, Target, Velocity  float64
	Stiffness, Damping, Epsilon float64
}

func NewSpring(position, target float64) Spring {
	return Spring{Position: position, Target: target, Stiffness: 360, Damping: 36, Epsilon: .001}
}

func (s Spring) Settled() bool {
	eps := max(1e-9, s.Epsilon)
	return math.Abs(s.Position-s.Target) <= eps && math.Abs(s.Velocity) <= eps
}

// Release chooses an endpoint from the projected position of a normalized
// page drag. Keep the input velocity for a continuous transition on release.
func (s *Spring) Release(progress, velocity float64) {
	s.Position, s.Velocity = min(1, max(0, progress)), velocity
	s.Target = 0
	if s.Position+.12*velocity >= .5 {
		s.Target = 1
	}
}

// Step solves x” + damping*x' + stiffness*(x-target) = 0 exactly so a missed
// 120 Hz frame does not change the trajectory or destabilize a stiff spring.
func (s *Spring) Step(seconds float64) float64 {
	if seconds <= 0 {
		return s.Position
	}
	x, v := s.Position-s.Target, s.Velocity
	a, k := max(0, s.Damping)/2, max(0, s.Stiffness)
	d := a*a - k
	var c, h float64
	switch {
	case d > 1e-9:
		w := math.Sqrt(d)
		// Form the decaying exponentials directly to avoid cosh overflow.
		lo, hi := math.Exp(-k/(a+w)*seconds), math.Exp(-(a+w)*seconds)
		c, h = (lo+hi)/2, (lo-hi)/(2*w)
	case d < -1e-9:
		w := math.Sqrt(-d)
		sin, cos := math.Sincos(w * seconds)
		decay := math.Exp(-a * seconds)
		c, h = decay*cos, decay*sin/w
	default:
		c = math.Exp(-a * seconds)
		h = seconds * c
	}
	s.Position = s.Target + x*c + (v+a*x)*h
	s.Velocity = v*c - (k*x+a*v)*h
	if s.Settled() {
		s.Position, s.Velocity = s.Target, 0
	}
	return s.Position
}
