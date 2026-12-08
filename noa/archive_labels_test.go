package noa

import (
	"strings"
	"testing"
)

// 归档渲染出来的标题与标签是中文，正文逐字保留。
//
// 上游曾把它们整体翻成英文（c425109）。分叉要的是中文面板文案，所以合并时
// 反向回退；这条测试把方向钉住，再被翻一次就会在这里失败。
func TestArchiveLabelsAreChinese(t *testing.T) {
	child := CompressionBlock{BlockID: "b1", Tier: 1, StartRef: "m00001", EndRef: "m00004",
		Summary: "child summary", ArchiveRel: "tier1/b1.md", ArchivePath: "/archives/tier1/b1.md"}
	body := string(RenderArchive(ArchiveRenderInput{
		BlockID: "b2", Tier: 2, StartRef: "m00001", EndRef: "m00009",
		Summary: "parent summary",
		Entries: []ArchiveEntry{{Block: &child}},
	}))
	for _, want := range []string{
		"# 归档 b2 · Tier 2 · m00001–m00009\n",
		"**摘要**（当前在上下文中生效的版本）：\n\n> parent summary\n",
		"> 下级归档：[`tier1/b1.md`](../tier1/b1.md)\n",
		"> 绝对路径：`/archives/tier1/b1.md`\n",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("归档里没有 %q:\n%s", want, body)
		}
	}
	for _, unwant := range []string{"# Archive ", "**Summary**", "> Child archive:", "> Absolute path:"} {
		if strings.Contains(body, unwant) {
			t.Errorf("归档里出现英文标签 %q:\n%s", unwant, body)
		}
	}
}
