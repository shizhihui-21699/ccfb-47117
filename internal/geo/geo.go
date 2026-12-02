// Package geo provides the plane geometry used for street frontage work.
//
// Coordinate system: x grows to the east, y grows to the north, units are
// metres. This is a local projected plane, not WGS-84 - the place-name office
// works from a city survey drawing that is already projected.
package geo

import "math"

// Epsilon is the tolerance for treating lengths and angles as zero.
const Epsilon = 1e-9

// Point is a position in metres on the local plane.
type Point struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

// Add returns p+q.
func (p Point) Add(q Point) Point { return Point{p.X + q.X, p.Y + q.Y} }

// Sub returns p-q.
func (p Point) Sub(q Point) Point { return Point{p.X - q.X, p.Y - q.Y} }

// Scale returns p*s.
func (p Point) Scale(s float64) Point { return Point{p.X * s, p.Y * s} }

// Dot returns the scalar product.
func (p Point) Dot(q Point) float64 { return p.X*q.X + p.Y*q.Y }

// Cross returns the z component of the 2-D cross product.
// It is positive when q is to the left of p (counter-clockwise).
func (p Point) Cross(q Point) float64 { return p.X*q.Y - p.Y*q.X }

// Len returns the Euclidean length.
func (p Point) Len() float64 { return math.Hypot(p.X, p.Y) }

// Dist returns the distance between two points.
func (p Point) Dist(q Point) float64 { return p.Sub(q).Len() }

// Unit returns p scaled to unit length. A zero vector is returned unchanged.
func (p Point) Unit() Point {
	l := p.Len()
	if l < Epsilon {
		return Point{}
	}
	return p.Scale(1 / l)
}

// Left returns the vector 90 degrees counter-clockwise from p, i.e. the
// direction on the walker's left when walking along p.
func (p Point) Left() Point { return Point{-p.Y, p.X} }

// Polyline is an ordered list of points. It is the axis of a road: doorplate
// numbers are measured along it and the side of a building is its signed
// distance from it.
type Polyline struct {
	Points []Point
}

// NewPolyline returns a polyline through pts. At least two points are required;
// NewPolyline panics otherwise.
func NewPolyline(pts []Point) Polyline {
	if len(pts) < 2 {
		panic("geo: polyline needs at least two points")
	}
	return Polyline{Points: append([]Point(nil), pts...)}
}

// Segments returns the number of straight segments.
func (pl Polyline) Segments() int { return len(pl.Points) - 1 }

// Length returns the total arc length.
func (pl Polyline) Length() float64 {
	var total float64
	for i := 0; i < pl.Segments(); i++ {
		total += pl.Points[i].Dist(pl.Points[i+1])
	}
	return total
}

// Projection is the result of projecting a point onto a polyline.
type Projection struct {
	// S is the arc length from the polyline start to the foot of the
	// perpendicular.
	S float64
	// Lateral is the signed perpendicular distance. Positive means the
	// point lies to the left of the walking direction.
	Lateral float64
	// Distance is the absolute perpendicular distance.
	Distance float64
	// Foot is the point on the axis closest to the projected point.
	Foot Point
	// Segment is the index of the segment the foot falls on.
	Segment int
}

// OnAxis reports whether the projected point is essentially on the axis.
func (pr Projection) OnAxis() bool { return pr.Distance < Epsilon }

// Project returns the projection of p onto the polyline.
func (pl Polyline) Project(p Point) Projection {
	best := Projection{Segment: 0}
	bestDist := math.Inf(1)
	var walked float64
	for i := 0; i < pl.Segments(); i++ {
		a, b := pl.Points[i], pl.Points[i+1]
		v := b.Sub(a)
		l := v.Len()
		if l < Epsilon {
			continue
		}
		t := p.Sub(a).Dot(v) / (l * l)
		if t < 0 {
			t = 0
		} else if t > 1 {
			t = 1
		}
		foot := a.Add(v.Scale(t))
		d := p.Dist(foot)
		if d < bestDist {
			dir := v.Unit()
			lateral := dir.Cross(p.Sub(foot))
			bestDist = d
			best = Projection{
				S:        walked + t*l,
				Lateral:  lateral,
				Distance: d,
				Foot:     foot,
				Segment:  i,
			}
		}
		walked += l
	}
	return best
}

// PointAt returns the point at arc length s along the polyline, clamped to the
// polyline extent.
func (pl Polyline) PointAt(s float64) Point {
	if s <= 0 {
		return pl.Points[0]
	}
	var walked float64
	for i := 0; i < pl.Segments(); i++ {
		a, b := pl.Points[i], pl.Points[i+1]
		l := a.Dist(b)
		if s <= walked+l || i == pl.Segments()-1 {
			if l < Epsilon {
				return a
			}
			return a.Add(b.Sub(a).Scale((s - walked) / l))
		}
		walked += l
	}
	return pl.Points[len(pl.Points)-1]
}

// Right returns the vector 90 degrees clockwise from p.
func (p Point) Right() Point { return Point{p.Y, -p.X} }
