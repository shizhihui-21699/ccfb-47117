package numbering

import (
	"fmt"
	"math"

	"doorplate/internal/geo"
	"doorplate/internal/model"
)

// axis is an oriented road axis ready for numbering: its start carries the
// first number and the walker's left-hand side carries odd numbers.
type axis struct {
	line    geo.Polyline
	length  float64
	slot    float64
	class   model.Class
	dirName string
}

// newAxis orients pts per the declared direction and wraps them in a polyline.
func newAxis(pts []geo.Point, dir model.Direction, slot float64) axis {
	return newAxisFrom(orient(pts, dir, model.Classify(pts)), slot)
}

// newAxisFrom wraps already-oriented pts without re-orienting them. Back lanes
// use it because their numbering start is the junction, which no compass
// direction expresses.
func newAxisFrom(oriented []geo.Point, slot float64) axis {
	line := geo.NewPolyline(oriented)
	return axis{line: line, length: line.Length(), slot: slot,
		class: model.Classify(oriented), dirName: dirNameOf(oriented)}
}

// orient returns pts reversed if needed so the polyline starts at the numbering
// origin.
//
//	auto: 东西走向自西向东,南北走向自南向北
//	W2E/E2W/S2N/N2S: 按声明方向
func orient(pts []geo.Point, dir model.Direction, class model.Class) []geo.Point {
	if dir == model.DirAuto {
		if class == model.ClassNS {
			dir = model.DirS2N
		} else {
			dir = model.DirW2E
		}
	}
	chord := model.Chord(pts)
	reverse := false
	switch dir {
	case model.DirE2W:
		reverse = chord.X > 0
	case model.DirN2S:
		reverse = chord.Y > 0
	case model.DirS2N:
		reverse = chord.Y < 0
	default: // W2E and anything unknown
		reverse = chord.X < 0
	}
	if !reverse {
		return append([]geo.Point(nil), pts...)
	}
	out := make([]geo.Point, len(pts))
	for i := range pts {
		out[i] = pts[len(pts)-1-i]
	}
	return out
}

// dirNameOf labels the numbering direction from the oriented chord.
func dirNameOf(pts []geo.Point) string {
	d := model.Chord(pts)
	if math.Abs(d.X) >= math.Abs(d.Y) {
		if d.X < 0 {
			return "自东向西"
		}
		return "自西向东"
	}
	if d.Y < 0 {
		return "自北向南"
	}
	return "自南向北"
}

// localDir returns the unit direction of the segment that arc length s falls on.
func (a axis) localDir(s float64) geo.Point {
	var walked float64
	for i := 0; i < a.line.Segments(); i++ {
		p, q := a.line.Points[i], a.line.Points[i+1]
		l := p.Dist(q)
		if s <= walked+l || i == a.line.Segments()-1 {
			return q.Sub(p).Unit()
		}
		walked += l
	}
	return geo.Point{}
}

// slotIndexFor maps an arc length to a slot index. Slot k spans
// [k*slot, (k+1)*slot), clamped to the axis extent.
func (a axis) slotIndexFor(s float64) int {
	if s < 0 {
		s = 0
	}
	if s > a.length {
		s = a.length
	}
	k := int(math.Floor(s/a.slot + 1e-9))
	maxK := int(math.Floor(a.length / a.slot))
	if maxK < 0 {
		maxK = 0
	}
	if k > maxK {
		k = maxK
	}
	return k
}

// baseFor returns the doorplate number carried by slot k on a side.
func baseFor(k int, side model.Side) int {
	if side == model.SideOdd {
		return 2*k + 1
	}
	return 2*k + 2
}

// route is a road or back lane axis together with its numbering metadata.
type route struct {
	id           string // unique key: "road:<id>" or "alley:<id>"
	dataID       string // the ID as it appears in the dataset
	name         string
	kind         string // "road" | "alley"
	isAlley      bool
	class        model.Class
	axis         axis
	width        float64
	priority     int
	parent       *route
	branchPrefix int // alleys: main-road number at the junction
}

func (rt *route) label() string {
	if rt.isAlley {
		return rt.name + "(支巷)"
	}
	return rt.name
}

// attachment couples a building to the route it is numbered on.
type attachment struct {
	b           *model.Building
	route       *route
	position    float64 // arc length along the axis, from the numbering start
	lateral     float64 // signed offset; positive = left of numbering direction
	side        model.Side
	distance    float64 // shortest footprint-to-axis distance
	frontageLen float64
	slot        int
	base        int
	onFrontage  bool
	inBlock     bool
	pinned      bool
	forced      bool
	corner      bool
	warnings    []string
}

// evaluate fits a building against a route and reports whether the building
// belongs to it.
func evaluate(b *model.Building, rt *route, cfg model.Config) (attachment, bool) {
	at := attachment{b: b, route: rt}

	// Position: 门口 if given, else the frontage edge midpoint, else centroid.
	cent := model.Centroid(b.Polygon)
	centProj := rt.axis.line.Project(cent)
	pos := centProj.S
	if b.Entrance != nil {
		pos = rt.axis.line.Project(*b.Entrance).S
	}

	// Side: the footprint's lateral offset where it is unambiguous.
	lat := centProj.Lateral
	half := rt.width / 2
	tol := cfg.ParallelToleranceDeg * math.Pi / 180
	_, flen, frontProj, hasFront := frontageEdge(b.Polygon, rt.axis, tol, half+cfg.Sidewalk)
	at.frontageLen = flen
	if hasFront {
		lat = frontProj.Lateral
		pos = frontProj.S
	}
	if b.Entrance != nil {
		ep := rt.axis.line.Project(*b.Entrance)
		pos = ep.S
		if math.Abs(ep.Lateral) > geo.Epsilon && math.Abs(ep.Lateral) < math.Abs(centProj.Lateral) {
			lat = ep.Lateral
		}
	}
	if math.Abs(lat) < 1e-6 {
		at.warnings = append(at.warnings, "建筑跨越道路轴线,单双号按重心方向推定")
		if centProj.Lateral == 0 {
			lat = 1e-6
		}
	}
	at.distance = footprintDistance(b.Polygon, rt.axis)
	at.position = clamp(pos, 0, rt.axis.length)
	at.lateral = lat
	at.side = model.SideOf(lat)
	at.slot = rt.axis.slotIndexFor(at.position)
	at.base = baseFor(at.slot, at.side)

	// 背街小巷只为进巷的建筑编支号:凡在主路沿街面走廊内的,一律挂主路号,
	// 免得临街铺面被编成"支号"。
	if rt.isAlley && rt.parent != nil {
		parentHalf := rt.parent.width / 2
		if d := footprintDistance(b.Polygon, rt.parent.axis); d <= parentHalf+cfg.Sidewalk {
			return at, false
		}
	}

	if hasFront && at.distance <= half+cfg.Sidewalk {
		at.onFrontage = true
		return at, true
	}
	if at.distance <= half+cfg.BlockDepth {
		at.inBlock = true
		at.warnings = append(at.warnings, "建筑位于院内,按进深归入道路并编附号")
		return at, true
	}
	return at, false
}

// frontageEdge returns the footprint edge that faces the road: among edges
// parallel to the local axis and lying within maxDist of it, the one nearest
// the axis. Edges farther out are not counted - a building whose edge is 40m
// behind the road has no frontage on it.
//
// The chosen edge's endpoints must lie on the same side of the axis; an edge
// straddling the axis is the road's own shoulder, not a frontage.
func frontageEdge(poly []geo.Point, a axis, tolRad, maxDist float64) (mid geo.Point, length float64, proj geo.Projection, ok bool) {
	limit := math.Abs(math.Sin(tolRad))
	bestAbsLat := math.Inf(1)
	for i := 0; i < len(poly); i++ {
		p, q := poly[i], poly[(i+1)%len(poly)]
		edge := q.Sub(p)
		l := edge.Len()
		if l < geo.Epsilon {
			continue
		}
		m := p.Add(edge.Scale(0.5))
		pr := a.line.Project(m)
		dir := a.localDir(pr.S)
		if dir.Len() < geo.Epsilon {
			continue
		}
		if pr.Distance > maxDist {
			continue
		}
		if math.Abs(edge.Unit().Cross(dir)) > limit {
			continue
		}
		if sideOf(p, a)*sideOf(q, a) < 0 {
			continue
		}
		if math.Abs(pr.Lateral) < bestAbsLat {
			bestAbsLat = math.Abs(pr.Lateral)
			mid, length, proj, ok = m, l, pr, true
		}
	}
	return mid, length, proj, ok
}

// sideOf returns the sign of a point's lateral offset; zero means essentially
// on the axis.
func sideOf(p geo.Point, a axis) float64 {
	l := a.line.Project(p).Lateral
	switch {
	case math.Abs(l) < 1e-6:
		return 0
	case l > 0:
		return 1
	}
	return -1
}

// footprintDistance returns the shortest distance from the footprint outline
// to the axis, testing vertices and edge midpoints.
func footprintDistance(poly []geo.Point, a axis) float64 {
	best := math.Inf(1)
	check := func(p geo.Point) {
		if d := a.line.Project(p).Distance; d < best {
			best = d
		}
	}
	for i := 0; i < len(poly); i++ {
		p, q := poly[i], poly[(i+1)%len(poly)]
		check(p)
		check(p.Add(q.Sub(p).Scale(0.5)))
	}
	return best
}

// precedes reports the office's tie-break order for two candidate routes.
// 沿街面长者优先,其次距轴线近者,道路优先于小巷,最后按优先级与声明顺序。
func (at attachment) outranks(other attachment, declOrder int) bool {
	if at.frontageLen != other.frontageLen {
		return at.frontageLen > other.frontageLen
	}
	if at.distance != other.distance {
		return at.distance < other.distance
	}
	if at.route.isAlley != other.route.isAlley {
		return !at.route.isAlley
	}
	if at.route.priority != other.route.priority {
		return at.route.priority < other.route.priority
	}
	return declOrder < 0
}

func clamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func (at attachment) describe() string {
	return fmt.Sprintf("%s,%s,沿轴%.1fm,距轴%.1fm", at.route.name, at.side.Chinese(), at.position, at.distance)
}
