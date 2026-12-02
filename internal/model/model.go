// Package model holds the place-name office's data: roads, alleys, buildings
// and the numbering policy.
//
// Domain rules implemented by this service (《门牌编号规范》practice):
//
//  1. 东西走向的道路自西向东编号,南北走向的道路自南向北编号。
//  2. 沿编号方向行走,左侧编单号,右侧编双号。
//  3. 号数由建筑沿街面到起点的距离确定,号位之间按"号距"预留空号,
//     以备日后插建。空号不必一次发完,发号后不回收。
//  4. 两栋建筑之间插建而该号位已被占用时,编附号(如 13-1)。
//  5. 背街小巷不单独命名编号,沿所接主路编支号(如 21支3)。
//  6. 路口转角建筑只能归属一条道路:按沿街面长度、距离、道路等级依次判定。
package model

import (
	"fmt"
	"math"

	"doorplate/internal/geo"
)

// Side is one side of a road relative to the numbering direction.
type Side string

const (
	// SideOdd 单号: the walker's left when walking in the numbering direction.
	SideOdd Side = "odd"
	// SideEven 双号: the walker's right.
	SideEven Side = "even"
)

// Chinese returns the administrative label.
func (s Side) Chinese() string {
	if s == SideOdd {
		return "单号"
	}
	return "双号"
}

// SideOf returns the side a signed lateral offset falls on.
// Positive lateral is left of the numbering direction, hence odd.
func SideOf(lateral float64) Side {
	if lateral > 0 {
		return SideOdd
	}
	return SideEven
}

// Direction is how a road declares its numbering start.
type Direction string

const (
	DirAuto Direction = "auto" // 由走向自动判定
	DirW2E  Direction = "W2E"  // 自西向东
	DirE2W  Direction = "E2W"  // 自东向西
	DirS2N  Direction = "S2N"  // 自南向北
	DirN2S  Direction = "N2S"  // 自北向南
)

// Class is the coarse orientation of a road.
type Class string

const (
	ClassEW Class = "EW" // 东西走向
	ClassNS Class = "NS" // 南北走向
)

// Chinese returns the administrative label.
func (c Class) Chinese() string {
	if c == ClassNS {
		return "南北走向"
	}
	return "东西走向"
}

// Road is a named street with a numbering policy.
type Road struct {
	ID        string      `json:"id"`
	Name      string      `json:"name"`
	Points    []geo.Point `json:"points"`
	Width     float64     `json:"width"`     // 道路宽度(米),用于沿街判定
	SlotWidth float64     `json:"slotWidth"` // 号距(米/号位)
	Direction Direction   `json:"direction"` // 编号起端;空值为 auto
	Priority  int         `json:"priority"`  // 转角争用次序,小者优先;主路小、支路大
}

// Alley is a back lane numbered as branch numbers of the road it joins.
type Alley struct {
	ID         string      `json:"id"`
	Name       string      `json:"name"`
	Points     []geo.Point `json:"points"`
	Width      float64     `json:"width"`
	SlotWidth  float64     `json:"slotWidth"` // 巷内号距,空值为配置默认
	ConnectsTo string      `json:"connectsTo"`
	Priority   int         `json:"priority"`
}

// Building is a lot with a footprint. Numbering attaches to the building; a
// footprint with several entrances should be split into several buildings at
// the data level (one address per gate).
type Building struct {
	ID       string      `json:"id"`
	Name     string      `json:"name"`
	Polygon  []geo.Point `json:"polygon"`
	Road     string      `json:"road"`     // 强制归属道路/小巷 ID,可空
	Entrance *geo.Point  `json:"entrance"` // 门口位置,可空;有值时优先据其判定朝向
}

// Network is the whole dataset for one district.
type Network struct {
	Roads     []Road     `json:"roads"`
	Alleys    []Alley    `json:"alleys"`
	Buildings []Building `json:"buildings"`
}

// Config holds tunable policy values. Zero values mean "use the default"; call
// WithDefaults before use.
type Config struct {
	// Sidewalk 是沿街面判定走廊的余量:建筑边到轴线的距离不超过
	// 道路半宽 + Sidewalk 时,视为沿街。
	Sidewalk float64 `json:"sidewalk"`
	// BlockDepth 是院内建筑(编附号)的最深进深:无沿街面但距轴线不超过此值
	// 的建筑,仍归该道路并落到所在号位。
	BlockDepth float64 `json:"blockDepth"`
	// ParallelToleranceDeg 是沿街面边与道路局部走向的最大夹角。
	ParallelToleranceDeg float64 `json:"parallelToleranceDeg"`
	// DefaultSlotWidth 是道路未填号距时的默认值。
	DefaultSlotWidth float64 `json:"defaultSlotWidth"`
	// AlleySlotWidth 是小巷未填号距时的默认值。
	AlleySlotWidth float64 `json:"alleySlotWidth"`
	// AlleyParity 为真时小巷同样适用单双号;为假时巷内按顺序编支号。
	AlleyParity bool `json:"alleyParity"`
	// Pinned 是已发号冻结表:建筑 ID → 已发号牌,重建时不改动。
	Pinned map[string]string `json:"-"`
}

// WithDefaults fills zero fields with the office's defaults.
func (c Config) WithDefaults() Config {
	if c.Sidewalk <= 0 {
		c.Sidewalk = 12
	}
	if c.BlockDepth <= 0 {
		c.BlockDepth = 60
	}
	if c.ParallelToleranceDeg <= 0 {
		c.ParallelToleranceDeg = 30
	}
	if c.DefaultSlotWidth <= 0 {
		c.DefaultSlotWidth = 20
	}
	if c.AlleySlotWidth <= 0 {
		c.AlleySlotWidth = 8
	}
	return c
}

// SlotWidthOrDefault returns the road's slot width or the configured default.
func (r Road) SlotWidthOrDefault(def float64) float64 {
	if r.SlotWidth > 0 {
		return r.SlotWidth
	}
	return def
}

// SlotWidthOrDefault returns the alley's slot width or the configured default.
func (a Alley) SlotWidthOrDefault(def float64) float64 {
	if a.SlotWidth > 0 {
		return a.SlotWidth
	}
	return def
}

// EffectiveDirection returns the declared direction, defaulting to auto.
func (r Road) EffectiveDirection() Direction {
	if r.Direction == "" {
		return DirAuto
	}
	return r.Direction
}

// Chords returns the start-to-end vector of the polyline.
func Chord(pts []geo.Point) geo.Point {
	if len(pts) < 2 {
		return geo.Point{}
	}
	return pts[len(pts)-1].Sub(pts[0])
}

// Classify derives the road class from its chord. A chord more east-west than
// north-south is 东西走向; a tie counts as 东西.
func Classify(pts []geo.Point) Class {
	d := Chord(pts)
	if math.Abs(d.X) >= math.Abs(d.Y) {
		return ClassEW
	}
	return ClassNS
}

// Validate reports structural problems that make numbering impossible.
func (n Network) Validate(cfg Config) error {
	roadIDs := map[string]bool{}
	for _, r := range n.Roads {
		if r.ID == "" {
			return fmt.Errorf("道路缺少 id")
		}
		if roadIDs[r.ID] {
			return fmt.Errorf("道路 id 重复: %s", r.ID)
		}
		roadIDs[r.ID] = true
		if len(r.Points) < 2 {
			return fmt.Errorf("道路 %s 至少需要两个节点", r.ID)
		}
	}
	alleyIDs := map[string]bool{}
	for _, a := range n.Alleys {
		if a.ID == "" {
			return fmt.Errorf("小巷缺少 id")
		}
		if alleyIDs[a.ID] {
			return fmt.Errorf("小巷 id 重复: %s", a.ID)
		}
		alleyIDs[a.ID] = true
		if len(a.Points) < 2 {
			return fmt.Errorf("小巷 %s 至少需要两个节点", a.ID)
		}
		if !roadIDs[a.ConnectsTo] {
			return fmt.Errorf("小巷 %s 接驳的主路 %q 不存在", a.ID, a.ConnectsTo)
		}
	}
	seen := map[string]bool{}
	for _, b := range n.Buildings {
		if b.ID == "" {
			return fmt.Errorf("建筑缺少 id")
		}
		if seen[b.ID] {
			return fmt.Errorf("建筑 id 重复: %s", b.ID)
		}
		seen[b.ID] = true
		if len(b.Polygon) < 3 {
			return fmt.Errorf("建筑 %s 的轮廓至少需要三个节点", b.ID)
		}
		if b.Road != "" && !roadIDs[b.Road] && !alleyIDs[b.Road] {
			return fmt.Errorf("建筑 %s 指定的道路/小巷 %q 不存在", b.ID, b.Road)
		}
	}
	return nil
}

// Centroid returns the arithmetic mean of the polygon vertices. For the convex
// lots used by the office this lies inside the footprint.
func Centroid(poly []geo.Point) geo.Point {
	var s geo.Point
	for _, p := range poly {
		s = s.Add(p)
	}
	return s.Scale(1 / float64(len(poly)))
}

// Bounds returns the axis-aligned bounding box of a footprint.
func Bounds(poly []geo.Point) (min, max geo.Point) {
	min, max = poly[0], poly[0]
	for _, p := range poly {
		min.X = math.Min(min.X, p.X)
		min.Y = math.Min(min.Y, p.Y)
		max.X = math.Max(max.X, p.X)
		max.Y = math.Max(max.Y, p.Y)
	}
	return min, max
}
