package summary

import (
	"math/rand"
	"testing"
)

// recordingGenerator 与 okGenerator 一样总能通过保真检查，但记录调用次数，
// 用于随机序列中核对“无变化不请求叙述”。
type recordingGenerator struct{ calls int }

func (g *recordingGenerator) Generate(facts []Fact, _ *Feedback) (string, error) {
	g.calls++
	text := ""
	for _, f := range facts {
		text += f.Entity + "的" + f.Attribute + "为" + f.Value + "；"
	}
	return text, nil
}

// 随机增量序列：每一步合并后摘要都必须通过 ValidateSummary，
// 且能无损编码/解码；版本号单调、只在真正有变化时增加。
func TestRandomIncrementSequence(t *testing.T) {
	rng := rand.New(rand.NewSource(20260115))
	entities := []string{"客户A", "客户a", "客户9", "客户10", "仓库", "订单", "文档"}
	attributes := []string{"人数", "预算", "容量", "编号", "章节", "Q3销量"}
	values := []string{"35人", "40人", "42人", "12.50万元", "15.5万元", "1,200箱",
		"20260115", "第3.5.2节", "8万", "1", "200", "3.5"}

	current := &Summary{Version: 1, Narrative: ""}
	for step := 0; step < 300; step++ {
		inc := randomIncrement(rng, entities, attributes, values)
		gen := &recordingGenerator{}
		before := *current
		next, report, err := Merge(current, inc, gen)
		if err != nil {
			t.Fatalf("step %d: Merge 出错: %v", step, err)
		}
		if err := ValidateSummary(next); err != nil {
			t.Fatalf("step %d: 摘要未通过校验: %v\nfacts=%+v", step, err, next.Facts)
		}
		// 编码往返无损。
		raw, err := Encode(next)
		if err != nil {
			t.Fatalf("step %d: Encode: %v", step, err)
		}
		decoded, err := Decode(raw)
		if err != nil {
			t.Fatalf("step %d: Decode: %v", step, err)
		}
		if decoded.Version != next.Version || len(decoded.Facts) != len(next.Facts) {
			t.Fatalf("step %d: 编码往返丢失内容", step)
		}
		// 旧摘要不被修改。
		if current.Version != before.Version || len(current.Facts) != len(before.Facts) {
			t.Fatalf("step %d: Merge 修改了旧摘要", step)
		}
		changed := len(report.Added)+len(report.Replaced)+len(report.Corrected) > 0
		if changed {
			if next == current {
				t.Fatalf("step %d: 有变化却返回了旧对象", step)
			}
			if next.Version != current.Version+1 {
				t.Fatalf("step %d: 版本应加 1", step)
			}
			if gen.calls != 1 {
				t.Fatalf("step %d: 有变化应恰好请求一次叙述，got %d", step, gen.calls)
			}
			current = next
		} else {
			if next != current {
				t.Fatalf("step %d: 无变化应返回同一个旧对象", step)
			}
			if gen.calls != 0 {
				t.Fatalf("step %d: 无变化不应请求叙述，got %d", step, gen.calls)
			}
		}
	}
}

func randomIncrement(rng *rand.Rand, entities, attributes, values []string) Increment {
	pick := func(list []string) string { return list[rng.Intn(len(list))] }
	var inc Increment
	for i := 0; i < rng.Intn(4); i++ {
		inc.NewFacts = append(inc.NewFacts, Triple{pick(entities), pick(attributes), pick(values)})
	}
	for i := 0; i < rng.Intn(3); i++ {
		inc.Corrections = append(inc.Corrections, Triple{pick(entities), pick(attributes), pick(values)})
	}
	return inc
}
