package numbering

import (
	"fmt"
	"math"
	"testing"

	"doorplate/internal/geo"
	"doorplate/internal/model"
	"doorplate/internal/sample"
)

func line(x1, y1, x2, y2 float64) []geo.Point {
	return []geo.Point{{X: x1, Y: y1}, {X: x2, Y: y2}}
}

func rect(x0, y0, w, h float64) []geo.Point {
	return []geo.Point{{X: x0, Y: y0}, {X: x0 + w, Y: y0}, {X: x0 + w, Y: y0 + h}, {X: x0, Y: y0 + h}}
}

func numOf(res Result, id string) (string, bool) {
	for _, a := range res.Assignments {
		if a.BuildingID == id {
			return a.Number, a.Kind != "unassigned"
		}
	}
	return "", false
}

// 东西向道路自西向东、左侧单号右侧双号,号数按到起点的距离落到号位。
func TestEastWestNumbersWestToEast(t *testing.T) {
	net := model.Network{
		Roads: []model.Road{{ID: "e", Name: "东西路", Points: line(0, 0, 400, 0),
			Width: 20, SlotWidth: 20}},
		Buildings: []model.Building{
			// 左侧(北) = 单号
			{ID: "N1", Polygon: rect(20, 11, 30, 30)},
			{ID: "N2", Polygon: rect(120, 11, 30, 30)},
			// 右侧(南) = 双号
			{ID: "S1", Polygon: rect(20, -41, 30, 30)},
			{ID: "S2", Polygon: rect(120, -41, 30, 30)},
		},
	}
	res, err := Number(net, model.Config{})
	if err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]string{"N1": "3", "N2": "13", "S1": "4", "S2": "14"} {
		if got, _ := numOf(res, id); got != want {
			t.Errorf("%s 号 = %q, 期望 %q", id, got, want)
		}
	}
}

// 南北向道路自南向北,号数彼此独立。
func TestNorthSouthNumbersSouthToNorth(t *testing.T) {
	net := model.Network{
		Roads: []model.Road{{ID: "n", Name: "南北路", Points: line(0, 400, 0, 0),
			Width: 20, SlotWidth: 20}},
		Buildings: []model.Building{
			// 输入方向倒了(自北向南给出),仍应自南向北编。
			{ID: "W1", Polygon: rect(-41, 20, 30, 30)},
			{ID: "W2", Polygon: rect(-41, 120, 30, 30)},
			{ID: "E1", Polygon: rect(11, 20, 30, 30)},
			{ID: "E2", Polygon: rect(11, 120, 30, 30)},
		},
	}
	res, err := Number(net, model.Config{})
	if err != nil {
		t.Fatal(err)
	}
	// 自南向北走,左侧为西 -> 单号。
	for id, want := range map[string]string{"W1": "3", "W2": "13", "E1": "4", "E2": "14"} {
		if got, _ := numOf(res, id); got != want {
			t.Errorf("%s 号 = %q, 期望 %q", id, got, want)
		}
	}
}

// 距起点不等号时,相邻建筑落在空号两侧,号数不相邻,体现预留空号。
func TestSpacingLeavesVacantSlots(t *testing.T) {
	net := model.Network{
		Roads: []model.Road{{ID: "e", Name: "东西路", Points: line(0, 0, 500, 0),
			Width: 20, SlotWidth: 25}},
		Buildings: []model.Building{
			{ID: "A", Polygon: rect(10, 11, 20, 20)},  // 10m -> 号位 0 -> 3
			{ID: "B", Polygon: rect(160, 11, 20, 20)}, // 160m -> 号位 6 -> 15
		},
	}
	res, err := Number(net, model.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := numOf(res, "A"); got != "1" {
		t.Errorf("A = %q", got)
	}
	if got, _ := numOf(res, "B"); got != "13" {
		t.Errorf("B = %q", got)
	}
}

// 两栋之间插建,号位已被占用时编附号;插建后原有号不变。
func TestInfillBecomesSubNumber(t *testing.T) {
	net := model.Network{
		Roads: []model.Road{{ID: "e", Name: "东西路", Points: line(0, 0, 400, 0),
			Width: 20, SlotWidth: 20}},
		Buildings: []model.Building{
			{ID: "A", Polygon: rect(40, 11, 10, 30)},  // 号位 2 -> 5
			{ID: "B", Polygon: rect(54, 11, 8, 30)},   // 同号位 -> 5-1
			{ID: "C", Polygon: rect(150, 11, 30, 30)}, // 号位 8 -> 17
		},
	}
	res, err := Number(net, model.Config{})
	if err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]string{"A": "5", "B": "5-1", "C": "17"} {
		if got, _ := numOf(res, id); got != want {
			t.Errorf("%s = %q, 期望 %q", id, got, want)
		}
	}
}

// 附号按插建发生的顺序递增。
func TestSubNumbersIncrement(t *testing.T) {
	net := model.Network{
		Roads: []model.Road{{ID: "e", Name: "东西路", Points: line(0, 0, 400, 0),
			Width: 20, SlotWidth: 20}},
		Buildings: []model.Building{
			{ID: "A", Polygon: rect(40, 11, 6, 30)},
			{ID: "B", Polygon: rect(47, 11, 6, 30)},
			{ID: "C", Polygon: rect(54, 11, 6, 30)},
		},
	}
	res, err := Number(net, model.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := numOf(res, "A"); got != "5" {
		t.Errorf("A = %q", got)
	}
	if got, _ := numOf(res, "B"); got != "5-1" {
		t.Errorf("B = %q", got)
	}
	if got, _ := numOf(res, "C"); got != "5-2" {
		t.Errorf("C = %q", got)
	}
}

// 背街小巷沿所接主路编支号,巷内建筑不单独占用主路号位。
func TestAlleyBranchNumbers(t *testing.T) {
	net := model.Network{
		Roads: []model.Road{{ID: "main", Name: "主路", Points: line(0, 0, 500, 0),
			Width: 20, SlotWidth: 20}},
		Alleys: []model.Alley{{ID: "lane", Name: "小巷",
			Points: line(100, 0, 100, 90), Width: 6, SlotWidth: 8, ConnectsTo: "main"}},
		Buildings: []model.Building{
			{ID: "L1", Polygon: rect(104, 26, 10, 10)},
			{ID: "L2", Polygon: rect(104, 50, 10, 10)},
		},
	}
	res, err := Number(net, model.Config{})
	if err != nil {
		t.Fatal(err)
	}
	// 巷口在主路 x=100 -> 号位 5 -> 单号 11 -> 支号前缀 "11支"。巷内自巷口起编。
	for id, want := range map[string]string{"L1": "11支1", "L2": "11支2"} {
		if got, _ := numOf(res, id); got != want {
			t.Errorf("%s = %q, 期望 %q", id, got, want)
		}
	}
}

// 路口转角建筑只能挂在一条路上:同时沿两路的只出一条号。
func TestCornerBuildingBelongsToOneRoadOnly(t *testing.T) {
	net := model.Network{
		Roads: []model.Road{
			{ID: "ew", Name: "东西路", Points: line(0, 0, 600, 0), Width: 20, SlotWidth: 20},
			{ID: "ns", Name: "南北路", Points: line(300, 0, 300, 400), Width: 20, SlotWidth: 20},
		},
		Buildings: []model.Building{
			// 东南角:东侧临南北路(y 向东 11m),北侧临东西路(x 向北? ) -> 转角
			{ID: "corner", Polygon: rect(311, 11, 30, 35)},
			// 普通沿街不转角
			{ID: "plain", Polygon: rect(40, 11, 30, 30)},
		},
	}
	res, err := Number(net, model.Config{})
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, a := range res.Assignments {
		if a.BuildingID == "corner" {
			count++
			if !a.Corner {
				t.Error("转角建筑未标记转角")
			}
		}
	}
	if count != 1 {
		t.Errorf("转角建筑出了 %d 条号,应为 1", count)
	}
}

// 强制指定的道路优先于自动判定,即便另一路更近。
func TestForcedRoute(t *testing.T) {
	net := model.Network{
		Roads: []model.Road{
			{ID: "ew", Name: "东西路", Points: line(0, 0, 600, 0), Width: 20, SlotWidth: 20},
			{ID: "ns", Name: "南北路", Points: line(300, 0, 300, 400), Width: 20, SlotWidth: 20},
		},
		Buildings: []model.Building{
			{ID: "b", Polygon: rect(311, -41, 30, 52), Road: "ns"},
		},
	}
	res, err := Number(net, model.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := numOf(res, "b"); !ok || got == "" {
		t.Fatalf("强制建筑未编号: %q", got)
	} else {
		for _, a := range res.Assignments {
			if a.BuildingID == "b" && a.RouteName != "南北路" {
				t.Errorf("归到 %s,应为南北路", a.RouteName)
			}
		}
	}
}

// 已发号冻结:重建时保留原号,占住号位。
func TestPinnedNumbers(t *testing.T) {
	net := model.Network{
		Roads: []model.Road{{ID: "e", Name: "东西路", Points: line(0, 0, 400, 0),
			Width: 20, SlotWidth: 20}},
		Buildings: []model.Building{
			{ID: "A", Polygon: rect(40, 11, 30, 30)}, // 本应 5
		},
	}
	res, err := Number(net, model.Config{Pinned: map[string]string{"A": "9"}})
	if err != nil {
		t.Fatal(err)
	}
	got, _ := numOf(res, "A")
	if got != "9" {
		t.Errorf("冻结号 = %q, 期望 9", got)
	}
	for _, a := range res.Assignments {
		if a.BuildingID == "A" && !a.Pinned {
			t.Error("未标记 Pinned")
		}
	}
}

// 号牌唯一性:全量样例不应出现重复号。
func TestSampleHasNoDuplicateNumbers(t *testing.T) {
	net := sample.District()
	res, err := Number(net, model.Config{Pinned: map[string]string{"B01": "3"}})
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]string{}
	for _, a := range res.Assignments {
		if a.Kind == "unassigned" {
			continue
		}
		key := a.RouteID + "/" + a.Number
		if prev, dup := seen[key]; dup {
			t.Errorf("重复号 %s: %s 与 %s", key, prev, a.BuildingID)
		}
		seen[key] = a.BuildingID
	}
	// 样例里应当正好有若干条规则被触发。
	var unassigned, corner, sub, alley, pinned int
	for _, a := range res.Assignments {
		switch {
		case a.Kind == "unassigned":
			unassigned++
		case a.Corner:
			corner++
		case a.Sub > 0:
			sub++
		case a.Kind == "alley":
			alley++
		case a.Pinned:
			pinned++
		}
	}
	if unassigned < 1 || corner < 2 || sub < 2 || alley < 2 || pinned < 1 {
		t.Errorf("规则覆盖不足: unassigned=%d corner=%d sub=%d alley=%d pinned=%d",
			unassigned, corner, sub, alley, pinned)
	}
}

// 数据校验:支巷接驳不存在的主路应报错。
func TestValidateAlleyParent(t *testing.T) {
	net := model.Network{
		Roads:  []model.Road{{ID: "r", Name: "路", Points: line(0, 0, 100, 0)}},
		Alleys: []model.Alley{{ID: "a", Name: "巷", Points: line(0, 0, 0, 50), ConnectsTo: "nope"}},
	}
	if err := net.Validate(model.Config{}.WithDefaults()); err == nil {
		t.Error("期望校验报错")
	}
}

// 东西向道路被倒着给点,仍自西向东编。
func TestReversedWestEastGeometry(t *testing.T) {
	net := model.Network{
		Roads: []model.Road{{ID: "e", Name: "东西路", Points: line(400, 0, 0, 0), Width: 20, SlotWidth: 20}},
		Buildings: []model.Building{
			{ID: "near", Polygon: rect(20, 11, 20, 20)}, // 靠西端
			{ID: "far", Polygon: rect(340, 11, 20, 20)}, // 靠东端
		},
	}
	res, err := Number(net, model.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := numOf(res, "near"); got != "3" {
		t.Errorf("near = %q, 期望 3(编号仍从西端起)", got)
	}
	if math.Abs(res.Routes[0].Length-400) > 1e-6 {
		t.Errorf("路长 %v", res.Routes[0].Length)
	}
	_ = fmt.Sprint
}
