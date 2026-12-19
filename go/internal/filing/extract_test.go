package filing

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 本地私有测试材料只从可选目录读取，不上传原件或解析文本。
func TestExtractOriginals(t *testing.T) {
	root := os.Getenv("FIN_TEST_PAGES")
	if root == "" {
		t.Skip("未提供 PDFium 原件文字缓存")
	}
	files, err := filepath.Glob(filepath.Join(root, "*.pdf.json"))
	if err != nil || len(files) == 0 {
		t.Fatal("没有可核验的原件")
	}
	for _, file := range files {
		id := filepath.Base(file)
		t.Run(id, func(t *testing.T) {
			raw, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			var pages []string
			if err = json.Unmarshal(raw, &pages); err != nil {
				t.Fatal(err)
			}
			st, err := Extract(pages, nil)
			if strings.HasPrefix(id, "601166") {
				if err == nil {
					t.Fatal("缺少表头却已通过")
				}
				return
			}
			if err != nil || st.Ticker != id[:6] {
				t.Fatalf("原件 %s %v", st.Ticker, err)
			}
			t.Log(st.Company, st.Year, st.Unit, st.Rows["revenue"].Page, st.Rows["revenue"].Current)
		})
	}
}

func TestSummaryGuards(t *testing.T) {
	sample := "公司代码：600600 公司简称：青岛啤酒\n2025 年年度报告\n主要会计数据 单位：元 币种：人民币\n2025 年 2024 年 本年比上年增减 2023 年\n营业收入 120 100 20.00% 90\n归属于上市公司股东的净利润 45 50 -10% 32\n经营活动产生的现金流量净额 14 10 40% 11"
	good, err := Extract([]string{sample}, nil)
	if err != nil || good.Rows["profit"].Current != "45" {
		t.Fatal(err)
	}
	for _, pair := range [][2]string{{"20.00%", "45.01%"}, {"人民币", "美元"}, {"单位：元", ""}, {"2024 年", "2021 年"}, {"年度报告", "年度报告摘要"}, {"经营活动", "筹资活动"}, {"本年比上年增减", "调整前调整后"}, {"公司代码", "公司代码：600519 公司代码"}} {
		if _, err := Extract([]string{strings.Replace(sample, pair[0], pair[1], 1)}, nil); err == nil {
			t.Errorf("误判 %v", pair)
		}
	}
}
