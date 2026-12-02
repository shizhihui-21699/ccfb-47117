package geo

import "testing"

func TestProjectSideAndPosition(t *testing.T) {
	// 自西向东的路轴。
	pl := NewPolyline([]Point{{0, 0}, {500, 0}})

	// 左侧(北)的点:横向为正(左),距离 10。
	pr := pl.Project(Point{120, 10})
	if pr.S != 120 || pr.Distance != 10 || pr.Lateral != 10 {
		t.Errorf("北侧投影 = %+v", pr)
	}
	// 右侧(南)。
	pr = pl.Project(Point{120, -10})
	if pr.Lateral != -10 {
		t.Errorf("南侧横向 = %v", pr.Lateral)
	}
	if pr.Segment != 0 || !pr.Foot.Equals(Point{120, 0}) {
		t.Errorf("垂足 = %+v", pr.Foot)
	}
}

func TestProjectClampsOutsideSegment(t *testing.T) {
	pl := NewPolyline([]Point{{0, 0}, {100, 0}})
	pr := pl.Project(Point{-30, 5})
	if pr.S != 0 {
		t.Errorf("越界投影 s = %v, 应夹到 0", pr.S)
	}
	pr = pl.Project(Point{140, 5})
	if pr.S != 100 {
		t.Errorf("越界投影 s = %v, 应夹到 100", pr.S)
	}
}

func TestProjectOnBentAxis(t *testing.T) {
	// L 形弯道:先向东 100m,再向北 100m。
	pl := NewPolyline([]Point{{0, 0}, {100, 0}, {100, 100}})
	pr := pl.Project(Point{100, 160})
	if pr.S < 100 || pr.S > 200 {
		t.Errorf("弯道后的 s = %v", pr.S)
	}
	if pr.Distance != 60 {
		t.Errorf("距弯道端点 = %v, 期望 60", pr.Distance)
	}
	// 自西向东 100m 后转向北,此时左为西:点在轴东侧(x=110)为右(-)。
	pr = pl.Project(Point{110, 40})
	if pr.Lateral >= 0 {
		t.Errorf("弯后东侧应为右(负),得 %v", pr.Lateral)
	}
}

func TestPolylinePointAt(t *testing.T) {
	pl := NewPolyline([]Point{{0, 0}, {100, 0}, {100, 100}})
	if p := pl.PointAt(150); p.Y != 50 || p.X != 100 {
		t.Errorf("PointAt(150) = %+v", p)
	}
	if pl.Length() != 200 {
		t.Errorf("length = %v", pl.Length())
	}
}

func TestLeftRight(t *testing.T) {
	east := Point{1, 0}
	if east.Left() != (Point{0, 1}) {
		t.Errorf("东的左=%+v", east.Left())
	}
	if east.Right() != (Point{0, -1}) {
		t.Errorf("东的右=%+v", east.Right())
	}
}

// Equals compares points with tolerance.
func (p Point) Equals(q Point) bool { return p.Dist(q) < Epsilon }
