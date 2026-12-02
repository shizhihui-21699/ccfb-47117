// Package sample holds a fictional district used for demos and tests.
//
// 虚构样例:栖霞区·梧溪街道。坐标单位米,x 向东、y 向北。
//
//	梧溪路  东西走向,主路,自西向东,路宽 24m,号距 20m
//	青云路  南北走向,主路,自南向北,路宽 18m,号距 16m
//	望江路  东西走向,次干,自西向东,路宽 14m,号距 18m
//	槐荫巷  背街小巷,接青云路东侧,沿主路编支号
//	石桥巷  背街小巷,接梧溪路南侧,沿主路编支号
//
// 地块均按"沿街面越过道路半宽约 1m"放置,与真实测绘图的沿街关系一致。
package sample

import (
	"doorplate/internal/geo"
	"doorplate/internal/model"
)

func pt(x, y float64) geo.Point { return geo.Point{X: x, Y: y} }

// rect 返回西南角为 (x0,y0)、宽 w、高 h 的矩形地块,按逆时针给出。
func rect(x0, y0, w, h float64) []geo.Point {
	return []geo.Point{
		pt(x0, y0), pt(x0+w, y0), pt(x0+w, y0+h), pt(x0, y0+h),
	}
}

// District returns the fictional district.
func District() model.Network {
	roads := []model.Road{
		{
			ID: "wx", Name: "梧溪路",
			Points:    []geo.Point{pt(0, 100), pt(400, 100), pt(800, 100), pt(1200, 100)},
			Width:     24,
			SlotWidth: 20,
			Direction: model.DirAuto, // 东西向 -> 自西向东
			Priority:  1,
		},
		{
			ID: "qy", Name: "青云路",
			Points:    []geo.Point{pt(600, 0), pt(600, 300), pt(600, 560)},
			Width:     18,
			SlotWidth: 16,
			Direction: model.DirAuto, // 南北向 -> 自南向北
			Priority:  2,
		},
		{
			ID: "wj", Name: "望江路",
			Points:    []geo.Point{pt(0, 260), pt(560, 260)},
			Width:     14,
			SlotWidth: 18,
			Direction: model.DirAuto,
			Priority:  5,
		},
	}
	alleys := []model.Alley{
		{
			ID: "hy", Name: "槐荫巷",
			Points:     []geo.Point{pt(621, 300), pt(690, 300)},
			Width:      6,
			SlotWidth:  8,
			ConnectsTo: "qy",
		},
		{
			ID: "sq", Name: "石桥巷",
			Points:     []geo.Point{pt(920, 88), pt(920, 50)},
			Width:      6,
			SlotWidth:  8,
			ConnectsTo: "wx",
		},
	}

	b := func(id, name string, poly []geo.Point, road string) model.Building {
		return model.Building{ID: id, Name: name, Polygon: poly, Road: road}
	}
	buildings := []model.Building{
		// —— 梧溪路北侧(单号):自西向东,左侧即北侧 ——
		b("B01", "区医院", rect(20, 112, 40, 34), ""),    // 5 号位(已发号冻结为 3)
		b("B02", "新华书店", rect(80, 112, 40, 30), ""),   // 11 号位
		b("B03", "梧溪路邮局", rect(140, 112, 40, 30), ""), // 17 号位
		// 37 号位:小学占满一个号位,两栋插建只能编附号
		b("B04", "梧溪路小学", rect(350, 112, 20, 34), ""),   // 37 号位
		b("B05", "小学门房", rect(372, 112, 12, 22), ""),    // 同号位 -> 37-1(插建)
		b("B06", "小学后勤楼", rect(360, 148, 16, 20), ""),   // 院内进深 -> 37-2
		b("B07", "梧溪广场", rect(700, 112, 60, 36), ""),    // 73 号位
		b("B26", "西北转角楼", rect(552, 112, 42, 38), "qy"), // 转角楼,指定挂青云路

		// —— 梧溪路南侧(双号) ——
		b("B08", "百货大楼", rect(20, 54, 40, 34), ""),   // 6 号位
		b("B09", "供销社", rect(80, 54, 40, 34), ""),    // 12 号位
		b("B24", "东南转角楼", rect(606, 50, 44, 38), ""), // 转角楼,自然归梧溪路
		b("B10", "梧溪新村", rect(700, 54, 60, 34), ""),  // 74 号位

		// —— 青云路西侧(单号):自南向北,左侧即西侧 ——
		b("B11", "青云路菜场", rect(556, 40, 23, 40), ""),    // 7 号位
		b("B12", "青云路中学", rect(550, 230, 29, 50), ""),   // 31 号位
		b("B16", "槐荫巷口西住宅", rect(556, 300, 23, 22), ""), // 39 号位

		// —— 青云路东侧(双号) ——
		b("B14", "青云路派出所", rect(621, 40, 30, 40), ""), // 8 号位
		b("B15", "青云大厦", rect(621, 420, 34, 40), ""),  // 56 号位

		// —— 槐荫巷内(接青云路东侧,编支号) ——
		b("B20", "王宅", rect(650, 320, 14, 14), ""), // 巷北侧(单号)
		b("B21", "李宅", rect(676, 284, 14, 12), ""), // 巷南侧(双号)

		// —— 石桥巷内(接梧溪路南侧,编支号) ——
		b("B22", "赵宅", rect(926, 60, 14, 14), ""),
		b("B23", "钱宅", rect(926, 38, 14, 14), ""),

		// —— 望江路(西段,离梧溪路 160m 以上,自成一街) ——
		b("B18", "望江路粮站", rect(40, 268, 30, 22), ""),   // 北侧(单号),7 号位
		b("B19", "望江路粮站对面", rect(40, 230, 30, 22), ""), // 南侧(双号),8 号位

		// —— 远离所有道路,用于演示未编号 ——
		b("B27", "山脚仓库", rect(1000, 400, 30, 30), ""),
	}

	// 已发号冻结见 cmd 的 -pinned 参数:区医院 1998 年已发 3 号牌,换发时保留。
	return model.Network{
		Roads: roads, Alleys: alleys, Buildings: buildings,
	}
}
