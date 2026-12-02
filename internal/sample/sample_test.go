package sample

import (
	"testing"

	"doorplate/internal/model"
)

// 样例数据本身必须结构合法,否则 README 中的演示无法运行。
func TestDistrictValid(t *testing.T) {
	net := District()
	if err := net.Validate(model.Config{}.WithDefaults()); err != nil {
		t.Fatalf("虚构样例不合法: %v", err)
	}
	// 三主路两小巷,且小巷都接主路。
	if len(net.Roads) != 3 || len(net.Alleys) != 2 {
		t.Fatalf("道路/小巷数 = %d/%d", len(net.Roads), len(net.Alleys))
	}
	ids := map[string]bool{}
	for _, r := range net.Roads {
		ids[r.ID] = true
	}
	for _, a := range net.Alleys {
		if !ids[a.ConnectsTo] {
			t.Errorf("小巷 %s 接驳 %q 不存在", a.ID, a.ConnectsTo)
		}
	}
}
