// Command doorplate 统计局地名办门牌编号服务。
//
// 用法:
//
//	doorplate -in district.json [-out result.json]
//	doorplate -in district.json -check        校验数据并打印锚点表
//	doorplate -demo                          使用内置示例数据
//	doorplate -demo -emit                     打印示例数据 JSON
//
// 输入为 model.Network 的 JSON;输出为各建筑门牌号及道路锚点表。
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"doorplate/internal/model"
	"doorplate/internal/numbering"
	"doorplate/internal/sample"
)

func main() {
	in := flag.String("in", "", "输入数据 JSON 文件")
	out := flag.String("out", "", "输出结果 JSON 文件(默认打印到标准输出)")
	check := flag.Bool("check", false, "校验数据并打印锚点与门牌一览")
	demo := flag.Bool("demo", false, "使用内置示例数据")
	emit := flag.Bool("emit", false, "与 -demo 合用,打印示例数据 JSON 而非计算结果")
	pinned := flag.String("pinned", "", "已发号冻结表 JSON,形如 {\"B01\":\"3\"}")
	flag.Parse()

	var net model.Network
	switch {
	case *demo:
		net = sample.District()
	case *in != "":
		data, err := os.ReadFile(*in)
		fatal(err)
		if err := json.Unmarshal(data, &net); err != nil {
			fatal(fmt.Errorf("解析 %s: %w", *in, err))
		}
	default:
		fmt.Fprintln(os.Stderr, "需要 -in 或 -demo")
		flag.Usage()
		os.Exit(2)
	}

	if *emit {
		data, err := json.MarshalIndent(net, "", "  ")
		fatal(err)
		os.Stdout.Write(data)
		fmt.Println()
		return
	}

	cfg := model.Config{}
	if *pinned != "" {
		if err := json.Unmarshal([]byte(*pinned), &cfg.Pinned); err != nil {
			fatal(fmt.Errorf("解析 -pinned: %w", err))
		}
	}
	res, err := numbering.Number(net, cfg)
	fatal(err)

	if *check {
		printCheck(res)
		return
	}
	writeResult(res, *out)
}

func writeResult(res numbering.Result, path string) {
	data, err := json.MarshalIndent(res, "", "  ")
	fatal(err)
	if path == "" {
		os.Stdout.Write(data)
		fmt.Println()
		return
	}
	fatal(os.WriteFile(path, append(data, '\n'), 0o644))
	fmt.Printf("已写出 %s: %d 个门牌, %d 条道路/巷\n", path, len(res.Assignments), len(res.Routes))
}

// printCheck prints the audit view a place-name clerk needs: every route's
// anchors in order, then all buildings, then the warnings.
func printCheck(res numbering.Result) {
	for _, rt := range res.Routes {
		fmt.Printf("\n%s  [%s %s]  长%.0fm 号距%.0fm  空号 单%d/双%d\n",
			rt.Name, rt.Class.Chinese(), rt.Direction, rt.Length, rt.SlotWidth, rt.VacantOdd, rt.VacantEven)
		for _, side := range []struct {
			label string
			val   model.Side
		}{{"单号", model.SideOdd}, {"双号", model.SideEven}} {
			var any bool
			for _, a := range rt.Anchors {
				if a.Side != side.val {
					continue
				}
				if !any {
					fmt.Println("  " + side.label + ":")
					any = true
				}
				mark := ""
				if a.Synthesized {
					mark += " (预留)"
				}
				if a.SubCount > 0 {
					mark += fmt.Sprintf(" +%d附号", a.SubCount)
				}
				fmt.Printf("    %-10s @%4.0fm%s\n", anchorLabel(rt, a.Base), a.Position, mark)
			}
		}
	}

	fmt.Printf("\n门牌一览(共 %d):\n", len(res.Assignments))
	for _, a := range res.Assignments {
		note := ""
		for _, flag := range []struct {
			on   bool
			text string
		}{{a.Corner, "转角"}, {a.Pinned, "已发"}, {a.Forced, "指定"}, {a.Kind == "alley", "支号"}} {
			if flag.on {
				note += " [" + flag.text + "]"
			}
		}
		if a.Kind == "unassigned" {
			fmt.Printf("  %-4s %-16s 未编号%s\n", a.BuildingID, a.Name, note)
		} else {
			fmt.Printf("  %-4s %-16s %-8s %-12s %-4s%s\n",
				a.BuildingID, a.Name, a.RouteName, a.Number, a.Side.Chinese(), note)
		}
		for _, w := range a.Warnings {
			fmt.Println("        ! " + w)
		}
	}
	for _, w := range res.Warnings {
		fmt.Println(" !", w)
	}
}

func anchorLabel(rt numbering.RouteReport, base int) string {
	if rt.Kind == "alley" {
		return fmt.Sprintf("%d支%d", rt.BranchPrefix, base)
	}
	return fmt.Sprintf("%d", base)
}

func fatal(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "错误:", err)
		os.Exit(1)
	}
}
