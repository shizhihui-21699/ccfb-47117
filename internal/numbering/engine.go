package numbering

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"doorplate/internal/geo"
	"doorplate/internal/model"
)

// Assignment is one building's issued number.
type Assignment struct {
	BuildingID string      `json:"buildingId"`
	Name       string      `json:"name"`
	Kind       string      `json:"kind"` // road | alley | unassigned
	RouteID    string      `json:"routeId,omitempty"`
	RouteName  string      `json:"routeName,omitempty"`
	Class      model.Class `json:"class,omitempty"`
	Direction  string      `json:"direction,omitempty"`
	Side       model.Side  `json:"side,omitempty"`
	Position   float64     `json:"position"`
	Base       int         `json:"base"`
	Sub        int         `json:"sub"`
	Number     string      `json:"number"`
	Pinned     bool        `json:"pinned"`
	Forced     bool        `json:"forced"`
	Corner     bool        `json:"corner"`
	Warnings   []string    `json:"warnings,omitempty"`
}

// Anchor is an occupied slot on a route. A synthesized anchor is a reserved
// position with no fronting lot, created for in-block buildings.
type Anchor struct {
	Side        model.Side `json:"side"`
	Base        int        `json:"base"`
	Position    float64    `json:"position"`
	BuildingID  string     `json:"buildingId,omitempty"`
	Synthesized bool       `json:"synthesized"`
	Pinned      bool       `json:"pinned"`
	SubCount    int        `json:"subCount"`
}

// RouteReport summarises one road or back lane after numbering.
type RouteReport struct {
	ID        string      `json:"id"`
	Name      string      `json:"name"`
	Kind      string      `json:"kind"`
	Class     model.Class `json:"class"`
	Direction string      `json:"direction"`
	Length    float64     `json:"length"`
	SlotWidth float64     `json:"slotWidth"`
	// BranchPrefix is the main-road number at the junction for a back lane
	// (e.g. 21 for 21支1…). It is zero for ordinary roads.
	BranchPrefix int      `json:"branchPrefix,omitempty"`
	Anchors      []Anchor `json:"anchors"`
	VacantOdd    int      `json:"vacantOdd"`
	VacantEven   int      `json:"vacantEven"`
}

// Result is the complete output of a numbering run.
type Result struct {
	Assignments []Assignment  `json:"assignments"`
	Routes      []RouteReport `json:"routes"`
	Warnings    []string      `json:"warnings,omitempty"`
}

// Number assigns every building a doorplate under the office's rules.
func Number(net model.Network, cfg model.Config) (Result, error) {
	cfg = cfg.WithDefaults()
	if err := net.Validate(cfg); err != nil {
		return Result{}, err
	}

	byDataID := map[string]*route{}
	var roads []*route
	for _, r := range net.Roads {
		rt := &route{
			id:       "road:" + r.ID,
			dataID:   r.ID,
			name:     r.Name,
			kind:     "road",
			axis:     newAxis(r.Points, r.EffectiveDirection(), r.SlotWidthOrDefault(cfg.DefaultSlotWidth)),
			width:    r.Width,
			priority: r.Priority,
		}
		byDataID[r.ID] = rt
		roads = append(roads, rt)
	}

	var alleys []*route
	for _, al := range net.Alleys {
		parent, ok := byDataID[al.ConnectsTo]
		if !ok || parent.isAlley {
			return Result{}, fmt.Errorf("小巷 %s 接驳的 %q 不是主路", al.ID, al.ConnectsTo)
		}
		if _, dup := byDataID[al.ID]; dup {
			return Result{}, fmt.Errorf("ID 重复: %s", al.ID)
		}
		pts, prefix := orientAlley(al, parent)
		rt := &route{
			id:           "alley:" + al.ID,
			dataID:       al.ID,
			name:         al.Name,
			kind:         "alley",
			isAlley:      true,
			axis:         newAxisFrom(pts, al.SlotWidthOrDefault(cfg.AlleySlotWidth)),
			width:        al.Width,
			parent:       parent,
			priority:     1000 + al.Priority,
			branchPrefix: prefix,
		}
		byDataID[al.ID] = rt
		alleys = append(alleys, rt)
	}

	all := append(append([]*route(nil), roads...), alleys...)
	order := map[*route]int{}
	for i, rt := range all {
		order[rt] = i
	}

	var res Result
	chosen := map[string]attachment{}

	for i := range net.Buildings {
		b := &net.Buildings[i]

		if b.Road != "" {
			rt, ok := byDataID[b.Road]
			if !ok {
				return Result{}, fmt.Errorf("建筑 %s 指定的道路 %q 不存在", b.ID, b.Road)
			}
			at, fronts := evaluate(b, rt, cfg)
			if !fronts {
				res.Assignments = append(res.Assignments, Assignment{
					BuildingID: b.ID, Name: b.Name, Kind: "unassigned",
					Warnings: []string{fmt.Sprintf("强制指定的 %s 并非其沿街道路,未编号", rt.name)},
				})
				continue
			}
			at.forced = true
			chosen[b.ID] = at
			continue
		}

		cands := candidates(b, all, order, cfg)
		if len(cands) == 0 {
			res.Assignments = append(res.Assignments, Assignment{
				BuildingID: b.ID, Name: b.Name, Kind: "unassigned",
				Warnings: []string{"不在任何道路的沿街面或院内进深范围内,未编号"},
			})
			continue
		}
		best := cands[0]
		if len(cands) > 1 && best.onFrontage && cands[1].onFrontage {
			best.corner = true
			best.warnings = append(best.warnings, fmt.Sprintf(
				"路口转角建筑:同时沿 %s 与 %s,按沿街面长度/距离/等级归入 %s,另一侧不编号",
				best.route.name, cands[1].route.name, best.route.name))
		}
		chosen[b.ID] = best
	}

	byRoute := map[*route][]attachment{}
	for _, at := range chosen {
		byRoute[at.route] = append(byRoute[at.route], at)
	}

	for _, rt := range all {
		atts := byRoute[rt]
		var as []Assignment
		var anchors []Anchor
		if rt.isAlley {
			as, anchors = numberAlley(rt, atts, cfg, &res)
		} else {
			as, anchors = numberRoad(rt, atts, cfg, &res)
		}
		res.Assignments = append(res.Assignments, as...)
		res.Routes = append(res.Routes, reportOf(rt, anchors))
	}

	sortAssignments(res.Assignments)
	return res, nil
}

// candidates evaluates a building against all routes and returns the best
// attachment per route, ranked per the office's tie-break order.
func candidates(b *model.Building, all []*route, order map[*route]int, cfg model.Config) []attachment {
	var out []attachment
	for _, rt := range all {
		if at, ok := evaluate(b, rt, cfg); ok {
			out = append(out, at)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		// 真正贴道路沿街面的归属优先于仅按进深归入的院内建筑。
		if out[i].onFrontage != out[j].onFrontage {
			return out[i].onFrontage
		}
		if out[i].onFrontage {
			// 沿街建筑:沿街面长者优先(转角楼明显朝向某一路)。
			if out[i].frontageLen != out[j].frontageLen {
				return out[i].frontageLen > out[j].frontageLen
			}
			if out[i].distance != out[j].distance {
				return out[i].distance < out[j].distance
			}
		} else {
			// 院内建筑:由最近的道路/巷管辖,才轮到主路优先。
			if out[i].distance != out[j].distance {
				return out[i].distance < out[j].distance
			}
		}
		if out[i].route.isAlley != out[j].route.isAlley {
			return !out[i].route.isAlley
		}
		if out[i].route.priority != out[j].route.priority {
			return out[i].route.priority < out[j].route.priority
		}
		return order[out[i].route] < order[out[j].route]
	})
	return out
}

// numberRoad issues numbers for one road.
func numberRoad(rt *route, atts []attachment, cfg model.Config, res *Result) ([]Assignment, []Anchor) {
	var out []Assignment
	anchors := map[model.Side][]*Anchor{}
	slotTaken := map[string]bool{}
	var queue []attachment

	find := func(side model.Side, base int) *Anchor {
		for _, a := range anchors[side] {
			if a.Base == base {
				return a
			}
		}
		return nil
	}
	addAnchor := func(a *Anchor) { anchors[a.Side] = append(anchors[a.Side], a) }

	// 1. Pinned numbers are frozen.
	pinnedIDs := map[string]bool{}
	for _, at := range atts {
		num, ok := cfg.Pinned[at.b.ID]
		if !ok {
			continue
		}
		base, err := strconv.Atoi(strings.TrimSpace(num))
		if err != nil || base <= 0 {
			rt.warn(res, "已发号 %q 不是正整数,忽略冻结", num)
			frozen := at
			frozen.pinned = false
			queue = append(queue, frozen)
			continue
		}
		side := model.SideEven
		if base%2 == 1 {
			side = model.SideOdd
		}
		if side != at.side {
			rt.warn(res, "建筑 %s 已发号 %d,与实测%s不符,保留已发号并冻结该号位",
				at.b.ID, base, at.side.Chinese())
		}
		frozen := at
		frozen.base = base
		frozen.side = side
		frozen.pinned = true
		key := fmt.Sprintf("%s:%d", side, base)
		if slotTaken[key] {
			rt.warn(res, "已发号 %d 在同一侧重复,后一处转为附号", base)
			queue = append(queue, frozen)
			continue
		}
		slotTaken[key] = true
		addAnchor(&Anchor{Side: side, Base: base, Position: frozen.position, BuildingID: at.b.ID, Pinned: true})
		as := assignmentOf(rt, frozen, base, 0, cfg)
		as.Pinned = true
		out = append(out, as)
		pinnedIDs[at.b.ID] = true
	}

	// 2. Fronting buildings claim their natural slot.
	var fronting, pending []attachment
	for _, at := range atts {
		if pinnedIDs[at.b.ID] {
			continue
		}
		if at.onFrontage {
			fronting = append(fronting, at)
		} else {
			pending = append(pending, at)
		}
	}
	sort.SliceStable(fronting, func(i, j int) bool {
		if fronting[i].position != fronting[j].position {
			return fronting[i].position < fronting[j].position
		}
		if fronting[i].frontageLen != fronting[j].frontageLen {
			return fronting[i].frontageLen > fronting[j].frontageLen
		}
		return fronting[i].b.ID < fronting[j].b.ID
	})
	// 同一号位上可能有两栋沿街建筑(如主楼与紧贴的门房)。占该号位的是沿街
	// 面最长的那一栋,其余按插建编附号,与"先前已发号"的先后无关——重建时
	// 结果必须稳定。
	claimer := map[string]int{}
	for i, at := range fronting {
		key := fmt.Sprintf("%s:%d", at.side, at.base)
		j, ok := claimer[key]
		if !ok || betterClaim(fronting[i], fronting[j]) {
			claimer[key] = i
		}
	}
	for i, at := range fronting {
		key := fmt.Sprintf("%s:%d", at.side, at.base)
		if claimer[key] != i || find(at.side, at.base) != nil {
			queue = append(queue, at)
			continue
		}
		slotTaken[key] = true
		addAnchor(&Anchor{Side: at.side, Base: at.base, Position: at.position, BuildingID: at.b.ID})
		out = append(out, assignmentOf(rt, at, at.base, 0, cfg))
	}

	// 3. In-block and conflicting buildings become sub numbers of the nearest
	//    anchor on their own side. A side with no anchor gets reserved anchors
	//    at the slots these buildings fall in.
	pending = append(pending, queue...)
	for _, side := range []model.Side{model.SideOdd, model.SideEven} {
		var group []attachment
		for _, at := range pending {
			if at.side == side {
				group = append(group, at)
			}
		}
		if len(group) == 0 {
			continue
		}
		if len(anchors[side]) == 0 {
			byBase := map[int]float64{}
			var bases []int
			for _, at := range group {
				if _, exist := byBase[at.base]; !exist {
					byBase[at.base] = at.position
					bases = append(bases, at.base)
				}
			}
			sort.Ints(bases)
			for _, base := range bases {
				addAnchor(&Anchor{Side: side, Base: base, Position: byBase[base], Synthesized: true})
			}
		}
		sort.SliceStable(group, func(i, j int) bool {
			// 同一号位上,贴街的插建(号位被占者)先编 -1,院内建筑随后。
			if group[i].onFrontage != group[j].onFrontage {
				return group[i].onFrontage
			}
			if group[i].position != group[j].position {
				return group[i].position < group[j].position
			}
			return group[i].b.ID < group[j].b.ID
		})
		for _, at := range group {
			anc := nearestAnchor(anchors[side], at.position)
			anc.SubCount++
			as := assignmentOf(rt, at, anc.Base, anc.SubCount, cfg)
			if at.onFrontage {
				as.Warnings = append(as.Warnings,
					fmt.Sprintf("号位 %d 已被占用,插建建筑编附号 %s", anc.Base, as.Number))
			}
			out = append(out, as)
		}
	}

	return out, flattenAnchors(anchors)
}

// numberAlley issues branch numbers within a back lane.
func numberAlley(rt *route, atts []attachment, cfg model.Config, res *Result) ([]Assignment, []Anchor) {
	if len(atts) == 0 {
		return nil, nil
	}
	sort.SliceStable(atts, func(i, j int) bool {
		if atts[i].position != atts[j].position {
			return atts[i].position < atts[j].position
		}
		if atts[i].side != atts[j].side {
			return atts[i].side == model.SideOdd
		}
		return atts[i].b.ID < atts[j].b.ID
	})

	var out []Assignment
	used := map[string]*Anchor{}
	var anchors []*Anchor

	// 巷内建筑按"巷内第几栋"顺序编支号:同一号位、同侧的插建编附号,不同号位
	// 依次递增。须先排出各号位的次序,号数才连续(1、2、3……),而不随实际
	// 号距留空。
	slotRank := map[int]int{}
	var slots []int
	for _, at := range atts {
		k := rt.axis.slotIndexFor(at.position)
		if _, ok := slotRank[k]; !ok {
			slotRank[k] = 0
			slots = append(slots, k)
		}
	}
	sort.Ints(slots)
	for i, k := range slots {
		slotRank[k] = i + 1
	}

	for _, at := range atts {
		n := slotRank[rt.axis.slotIndexFor(at.position)]
		key := fmt.Sprintf("%v:%d", at.side, n)
		if anc, taken := used[key]; taken {
			anc.SubCount++
			out = append(out, assignmentOf(rt, at, n, anc.SubCount, cfg))
			continue
		}
		anc := &Anchor{Side: at.side, Base: n, Position: at.position, BuildingID: at.b.ID}
		used[key] = anc
		anchors = append(anchors, anc)
		out = append(out, assignmentOf(rt, at, n, 0, cfg))
	}
	_ = res
	return out, sortAnchors(anchors)
}

// assignmentOf builds the assignment record for a numbered building.
func assignmentOf(rt *route, at attachment, base, sub int, cfg model.Config) Assignment {
	as := Assignment{
		BuildingID: at.b.ID,
		Name:       at.b.Name,
		Kind:       rt.kind,
		RouteID:    rt.dataID,
		RouteName:  routeName(rt),
		Class:      rt.axis.class,
		Direction:  rt.axis.dirName,
		Side:       at.side,
		Position:   round1(at.position),
		Base:       base,
		Sub:        sub,
		Forced:     at.forced,
		Corner:     at.corner,
		Warnings:   append([]string(nil), at.warnings...),
	}
	switch rt.kind {
	case "alley":
		as.Number = fmt.Sprintf("%d支%d", rt.branchPrefix, base)
	default:
		as.Number = strconv.Itoa(base)
	}
	if sub > 0 {
		as.Number += fmt.Sprintf("-%d", sub)
		if sub >= 9 {
			as.Warnings = append(as.Warnings,
				fmt.Sprintf("附号已达 -%d,建议重新划分号位或报批", sub))
		}
	}
	return as
}

func routeName(rt *route) string { return rt.name }

// betterClaim reports whether a should hold a shared slot instead of b: the
// longer frontage wins, then the building nearer the slot's start, then ID.
func betterClaim(a, b attachment) bool {
	if a.frontageLen != b.frontageLen {
		return a.frontageLen > b.frontageLen
	}
	if a.position != b.position {
		return a.position < b.position
	}
	return a.b.ID < b.b.ID
}

func nearestAnchor(anchors []*Anchor, pos float64) *Anchor {
	best := anchors[0]
	bestD := math.Inf(1)
	for _, a := range anchors {
		if d := math.Abs(a.Position - pos); d < bestD {
			best, bestD = a, d
		}
	}
	return best
}

func flattenAnchors(m map[model.Side][]*Anchor) []Anchor {
	var out []Anchor
	for _, side := range []model.Side{model.SideOdd, model.SideEven} {
		as := append([]*Anchor(nil), m[side]...)
		sort.SliceStable(as, func(i, j int) bool { return as[i].Base < as[j].Base })
		for _, a := range as {
			cp := *a
			cp.Position = round1(cp.Position)
			out = append(out, cp)
		}
	}
	return out
}

func sortAnchors(in []*Anchor) []Anchor {
	sort.SliceStable(in, func(i, j int) bool {
		if in[i].Side != in[j].Side {
			return in[i].Side == model.SideOdd
		}
		return in[i].Base < in[j].Base
	})
	var out []Anchor
	for _, a := range in {
		cp := *a
		cp.Position = round1(cp.Position)
		out = append(out, cp)
	}
	return out
}

func reportOf(rt *route, anchors []Anchor) RouteReport {
	occupied := map[model.Side]int{}
	for _, a := range anchors {
		occupied[a.Side]++
	}
	slots := int(math.Floor(rt.axis.length/rt.axis.slot)) + 1
	rep := RouteReport{
		ID: rt.dataID, Name: rt.name, Kind: rt.kind,
		Class: rt.axis.class, Direction: rt.axis.dirName,
		Length: round1(rt.axis.length), SlotWidth: rt.axis.slot,
		BranchPrefix: rt.branchPrefix,
		Anchors:      anchors,
	}
	rep.VacantOdd = maxInt(0, slots-occupied[model.SideOdd])
	rep.VacantEven = maxInt(0, slots-occupied[model.SideEven])
	return rep
}

func sortAssignments(as []Assignment) {
	sort.SliceStable(as, func(i, j int) bool {
		if as[i].RouteName != as[j].RouteName {
			return as[i].RouteName < as[j].RouteName
		}
		if as[i].Side != as[j].Side {
			return as[i].Side == model.SideOdd
		}
		if as[i].Base != as[j].Base {
			return as[i].Base < as[j].Base
		}
		return as[i].Sub < as[j].Sub
	})
}

func (rt *route) warn(res *Result, format string, args ...any) {
	res.Warnings = append(res.Warnings, fmt.Sprintf("[%s] %s", rt.name, fmt.Sprintf(format, args...)))
}

// orientAlley returns alley points ordered from the main road outward and the
// main-road doorplate number at the junction.
func orientAlley(al model.Alley, parent *route) ([]geo.Point, int) {
	par := parent.axis.line
	ji, jd := 0, math.Inf(1)
	for i, p := range al.Points {
		if d := par.Project(p).Distance; d < jd {
			ji, jd = i, d
		}
	}
	var pts []geo.Point
	if ji == len(al.Points)-1 {
		for i := len(al.Points) - 1; i >= 0; i-- {
			pts = append(pts, al.Points[i])
		}
	} else {
		pts = append(pts, al.Points[ji:]...)
	}
	pj := par.Project(pts[0])
	k := parent.axis.slotIndexFor(pj.S)
	side := model.SideOf(pj.Lateral)
	// 巷口在主路上占用的号位,与该侧面向巷内的那栋沿街建筑同号,因此按
	// 小巷起始走向的左右手判定,而不是巷口节点的横向位置。
	if len(pts) >= 2 {
		startDir := pts[1].Sub(pts[0]).Unit()
		side = model.SideOf(parent.axis.localDir(pj.S).Cross(startDir))
	}
	return pts, baseFor(k, side)
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func round1(v float64) float64 { return math.Round(v*10) / 10 }
