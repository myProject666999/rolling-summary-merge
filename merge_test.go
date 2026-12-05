package summary

import (
	"errors"
	"reflect"
	"testing"
)

// oldV3 是验收数据的起点：版本 3，三条未确认事实。
func oldV3() *Summary {
	return &Summary{
		Version: 3,
		Facts: []Fact{
			{Entity: "仓库", Attribute: "容量", Value: "1,200箱", Confirmed: false},
			{Entity: "客户A", Attribute: "人数", Value: "35人", Confirmed: false},
			{Entity: "客户A", Attribute: "预算", Value: "12.50万元", Confirmed: false},
		},
	}
}

func factKey(f Fact) Key { return Key{f.Entity, f.Attribute} }

// 验收主场景：v3 +（新事实 人数40、编号20260115；更正 预算15.5）→ v4。
func TestMergeAcceptanceV3ToV4(t *testing.T) {
	inc := Increment{
		NewFacts: []Triple{
			{Entity: "客户A", Attribute: "人数", Value: "40人"},
			{Entity: "订单", Attribute: "编号", Value: "20260115"},
		},
		Corrections: []Triple{
			{Entity: "客户A", Attribute: "预算", Value: "15.5万元"},
		},
	}

	wantFacts := []Fact{
		{Entity: "仓库", Attribute: "容量", Value: "1,200箱", Confirmed: false},
		{Entity: "客户A", Attribute: "人数", Value: "40人", Confirmed: false},
		{Entity: "客户A", Attribute: "预算", Value: "15.5万元", Confirmed: true},
		{Entity: "订单", Attribute: "编号", Value: "20260115", Confirmed: false},
	}

	t.Run("三次尝试第三次通过", func(t *testing.T) {
		gen := &scriptedGenerator{responses: []scriptedResponse{
			// 第一段漏掉 20260115。
			{text: "仓库容量1,200箱，客户A人数40人，客户A预算15.5万元。"},
			// 第二段多出 35。
			{text: "仓库容量1,200箱，客户A人数40人（原35人），客户A预算15.5万元，订单编号20260115。"},
			// 第三段完全对得上。
			{text: "仓库容量1,200箱，客户A人数40人，客户A预算15.5万元，订单编号20260115。"},
		}}
		got, report, err := Merge(oldV3(), inc, gen)
		if err != nil {
			t.Fatalf("Merge 返回错误: %v", err)
		}
		if got.Version != 4 {
			t.Errorf("版本 = %d, want 4", got.Version)
		}
		if !reflect.DeepEqual(got.Facts, wantFacts) {
			t.Errorf("事实不匹配:\n got %v\nwant %v", got.Facts, wantFacts)
		}
		if gen.callCount() != 3 {
			t.Errorf("叙述接口调用次数 = %d, want 3", gen.callCount())
		}
		if got.Narrative != gen.responses[2].text {
			t.Errorf("叙述应取第三段，got %q", got.Narrative)
		}
		if len(report.Rejected) != 0 {
			t.Errorf("不应有拒绝项，got %v", report.Rejected)
		}
		wantAdded := []Key{{"订单", "编号"}}
		wantReplaced := []Key{{"客户A", "人数"}}
		wantCorrected := []Key{{"客户A", "预算"}}
		if !reflect.DeepEqual(report.Added, wantAdded) {
			t.Errorf("Added = %v, want %v", report.Added, wantAdded)
		}
		if !reflect.DeepEqual(report.Replaced, wantReplaced) {
			t.Errorf("Replaced = %v, want %v", report.Replaced, wantReplaced)
		}
		if !reflect.DeepEqual(report.Corrected, wantCorrected) {
			t.Errorf("Corrected = %v, want %v", report.Corrected, wantCorrected)
		}
		// 第一次无反馈，第二、三次带反馈。
		if gen.calls[0].feedback != nil {
			t.Errorf("第一次生成不应带反馈")
		}
		if gen.calls[1].feedback == nil || gen.calls[2].feedback == nil {
			t.Errorf("重试必须带反馈")
		}
	})

	t.Run("三段都错返回保真错误且旧摘要不变", func(t *testing.T) {
		gen := &scriptedGenerator{responses: []scriptedResponse{
			{text: "仓库容量1,200箱，客户A人数40人，客户A预算15.5万元。"}, // 缺 20260115、缺实体订单
			{text: "客户A有35人。"}, // 多处不符
			{text: "什么数字都没有。"},
		}}
		old := oldV3()
		got, _, err := Merge(old, inc, gen)
		if !errors.Is(err, ErrFidelity) {
			t.Fatalf("err = %v, want ErrFidelity", err)
		}
		if got != nil {
			t.Errorf("保真失败不应返回摘要")
		}
		if gen.callCount() != 3 {
			t.Errorf("应恰好尝试三次，got %d", gen.callCount())
		}
		// 旧摘要保持原样。
		want := oldV3()
		if !reflect.DeepEqual(old, want) {
			t.Errorf("旧摘要被修改:\n got %v\nwant %v", old, want)
		}
	})

	t.Run("应有记号集合为 1、15.5、200、20260115、40", func(t *testing.T) {
		// 直接按合并后事实的实体、属性、取值计算应有集合。
		set := tokenSet("1,200箱", "40人", "15.5万元", "20260115",
			"仓库", "容量", "客户A", "人数", "客户A", "预算", "订单", "编号")
		want := map[string]struct{}{"1": {}, "200": {}, "40": {}, "15.5": {}, "20260115": {}}
		if !reflect.DeepEqual(set, want) {
			t.Errorf("记号集合 = %v, want %v", set, want)
		}
		if _, ok := set["35"]; ok {
			t.Errorf("不应包含 35")
		}
		if _, ok := set["12.50"]; ok {
			t.Errorf("不应包含 12.50")
		}
	})
}

// 在版本 4 上做三组实验。
func v4Summary() *Summary {
	return &Summary{
		Version: 4,
		Facts: []Fact{
			{Entity: "仓库", Attribute: "容量", Value: "1,200箱", Confirmed: false},
			{Entity: "客户A", Attribute: "人数", Value: "40人", Confirmed: false},
			{Entity: "客户A", Attribute: "预算", Value: "15.5万元", Confirmed: true},
			{Entity: "订单", Attribute: "编号", Value: "20260115", Confirmed: false},
		},
	}
}

func TestMergeOnV4(t *testing.T) {
	t.Run("确认事实被拒绝且无变化：版本仍4、不请求叙述", func(t *testing.T) {
		inc := Increment{NewFacts: []Triple{
			{Entity: "客户A", Attribute: "预算", Value: "20万元"},
			{Entity: "客户A", Attribute: "人数", Value: "40人"}, // 取值相同，无变化
		}}
		gen := &okGenerator{}
		old := v4Summary()
		got, report, err := Merge(old, inc, gen)
		if err != nil {
			t.Fatal(err)
		}
		if got != old {
			t.Errorf("无变化时必须返回同一个旧摘要对象")
		}
		if got.Version != 4 {
			t.Errorf("版本 = %d, want 4", got.Version)
		}
		if gen.calls != 0 {
			t.Errorf("无变化时不应请求叙述接口，调用 %d 次", gen.calls)
		}
		wantRejected := []RejectedItem{{Key: Key{"客户A", "预算"}, Value: "20万元"}}
		if !reflect.DeepEqual(report.Rejected, wantRejected) {
			t.Errorf("Rejected = %v, want %v", report.Rejected, wantRejected)
		}
		if len(report.Added)+len(report.Replaced)+len(report.Corrected) != 0 {
			t.Errorf("无变化时报告只应有拒绝列表，got %+v", report)
		}
	})

	t.Run("新事实20万被拒绝、更正15.5与现状相同：结果相同", func(t *testing.T) {
		inc := Increment{
			NewFacts: []Triple{{Entity: "客户A", Attribute: "预算", Value: "20万元"}},
			Corrections: []Triple{
				{Entity: "客户A", Attribute: "预算", Value: "15.5万元"},
			},
		}
		gen := &okGenerator{}
		old := v4Summary()
		got, report, err := Merge(old, inc, gen)
		if err != nil {
			t.Fatal(err)
		}
		if got != old || got.Version != 4 {
			t.Errorf("应无变化并返回旧摘要，got %+v", got)
		}
		if gen.calls != 0 {
			t.Errorf("不应请求叙述接口")
		}
		if len(report.Rejected) != 1 || report.Rejected[0].Value != "20万元" {
			t.Errorf("拒绝列表应保留 20万元，got %v", report.Rejected)
		}
		if len(report.Corrected) != 0 {
			t.Errorf("与已确认现状相同的更正不算变化，got %v", report.Corrected)
		}
	})

	t.Run("新事实20万被拒绝、更正18万：预算变18万且确认，版本5", func(t *testing.T) {
		inc := Increment{
			NewFacts: []Triple{{Entity: "客户A", Attribute: "预算", Value: "20万元"}},
			Corrections: []Triple{
				{Entity: "客户A", Attribute: "预算", Value: "18万元"},
			},
		}
		gen := &okGenerator{}
		got, report, err := Merge(v4Summary(), inc, gen)
		if err != nil {
			t.Fatal(err)
		}
		if got.Version != 5 {
			t.Fatalf("版本 = %d, want 5", got.Version)
		}
		budget := findFact(got.Facts, Key{"客户A", "预算"})
		if budget.Value != "18万元" || !budget.Confirmed {
			t.Errorf("预算 = %+v, want 18万元 且已确认", budget)
		}
		if len(report.Rejected) != 1 || report.Rejected[0].Value != "20万元" {
			t.Errorf("拒绝列表仍应保留 20万元，got %v", report.Rejected)
		}
		// 同一个键既被新事实触及又被更正，只记为更正。
		if !reflect.DeepEqual(report.Corrected, []Key{{"客户A", "预算"}}) {
			t.Errorf("Corrected = %v", report.Corrected)
		}
		if len(report.Replaced) != 0 {
			t.Errorf("不应出现在 Replaced，got %v", report.Replaced)
		}
		if gen.calls != 1 {
			t.Errorf("应请求一次叙述接口，got %d", gen.calls)
		}
	})
}

// 新事实同键多次出现，以后出现的为准。
func TestNewFactsLastWins(t *testing.T) {
	inc := Increment{NewFacts: []Triple{
		{Entity: "客户A", Attribute: "人数", Value: "41人"},
		{Entity: "客户A", Attribute: "人数", Value: "42人"},
	}}
	gen := &okGenerator{}
	got, report, err := Merge(v4Summary(), inc, gen)
	if err != nil {
		t.Fatal(err)
	}
	if got.Version != 5 {
		t.Fatalf("版本 = %d, want 5", got.Version)
	}
	f := findFact(got.Facts, Key{"客户A", "人数"})
	if f.Value != "42人" || f.Confirmed {
		t.Errorf("人数 = %+v, want 42人 未确认", f)
	}
	if !reflect.DeepEqual(report.Replaced, []Key{{"客户A", "人数"}}) {
		t.Errorf("Replaced = %v", report.Replaced)
	}
}

// 排序边界：客户a 在 客户A 之后；客户10 在 客户9 之前（按字节）。
func TestSortByteOrder(t *testing.T) {
	inc := Increment{NewFacts: []Triple{
		{Entity: "客户a", Attribute: "x", Value: "1"},
		{Entity: "客户A", Attribute: "x", Value: "2"},
		{Entity: "客户10", Attribute: "x", Value: "3"},
		{Entity: "客户9", Attribute: "x", Value: "4"},
	}}
	gen := &okGenerator{}
	got, _, err := Merge(&Summary{Version: 0}, inc, gen)
	if err != nil {
		t.Fatal(err)
	}
	var entities []string
	for _, f := range got.Facts {
		entities = append(entities, f.Entity)
	}
	want := []string{"客户10", "客户9", "客户A", "客户a"}
	if !reflect.DeepEqual(entities, want) {
		t.Errorf("实体顺序 = %v, want %v", entities, want)
	}
	if err := ValidateSummary(got); err != nil {
		t.Errorf("合并结果应通过校验: %v", err)
	}
}

// 更正的键不存在时新增一条已确认事实，版本加 1。
func TestCorrectionCreatesConfirmedFact(t *testing.T) {
	inc := Increment{Corrections: []Triple{
		{Entity: "新实体", Attribute: "新属性", Value: "新值"},
	}}
	gen := &okGenerator{}
	got, report, err := Merge(&Summary{Version: 1}, inc, gen)
	if err != nil {
		t.Fatal(err)
	}
	if got.Version != 2 {
		t.Errorf("版本 = %d, want 2", got.Version)
	}
	f := findFact(got.Facts, Key{"新实体", "新属性"})
	if f.Value != "新值" || !f.Confirmed {
		t.Errorf("新事实 = %+v, 应已确认", f)
	}
	if !reflect.DeepEqual(report.Corrected, []Key{{"新实体", "新属性"}}) {
		t.Errorf("Corrected = %v", report.Corrected)
	}
	if len(report.Added) != 0 {
		t.Errorf("更正产生的新增不应同时计入 Added，got %v", report.Added)
	}
}

// 增量完全为空：按没有变化处理，不请求叙述接口。
func TestEmptyIncrement(t *testing.T) {
	gen := &okGenerator{}
	old := oldV3()
	got, report, err := Merge(old, Increment{}, gen)
	if err != nil {
		t.Fatal(err)
	}
	if got != old {
		t.Errorf("应返回同一个旧摘要对象")
	}
	if gen.calls != 0 {
		t.Errorf("不应请求叙述接口")
	}
	if len(report.Rejected) != 0 || len(report.Added) != 0 ||
		len(report.Replaced) != 0 || len(report.Corrected) != 0 {
		t.Errorf("报告应为空，got %+v", report)
	}
}

// 空串参数：整个 Merge 返回参数错误，旧摘要不动。
func TestEmptyStringParameters(t *testing.T) {
	gen := &okGenerator{}
	badIncrements := []Increment{
		{NewFacts: []Triple{{Entity: "", Attribute: "人数", Value: "1"}}},
		{NewFacts: []Triple{{Entity: "客户A", Attribute: "", Value: "1"}}},
		{NewFacts: []Triple{{Entity: "客户A", Attribute: "人数", Value: ""}}},
		{Corrections: []Triple{{Entity: "客户A", Attribute: "", Value: "1"}}},
	}
	for i, inc := range badIncrements {
		old := oldV3()
		got, _, err := Merge(old, inc, gen)
		if !errors.Is(err, ErrInvalidParameter) {
			t.Errorf("case %d: err = %v, want ErrInvalidParameter", i, err)
		}
		if got != nil {
			t.Errorf("case %d: 失败时不应返回摘要", i)
		}
		if !reflect.DeepEqual(old, oldV3()) {
			t.Errorf("case %d: 旧摘要被修改", i)
		}
	}
	// 旧摘要自身含空串同样报错。
	badOld := &Summary{Version: 1, Facts: []Fact{{Entity: "x", Attribute: "y", Value: ""}}}
	if _, _, err := Merge(badOld, Increment{NewFacts: []Triple{{Entity: "a", Attribute: "b", Value: "c"}}}, gen); !errors.Is(err, ErrInvalidParameter) {
		t.Errorf("旧摘要含空串应报参数错误，got %v", err)
	}
	// nil 参数。
	if _, _, err := Merge(nil, Increment{}, gen); !errors.Is(err, ErrInvalidParameter) {
		t.Errorf("nil 旧摘要应报参数错误，got %v", err)
	}
	if _, _, err := Merge(oldV3(), Increment{}, nil); !errors.Is(err, ErrInvalidParameter) {
		t.Errorf("nil 生成器应报参数错误，got %v", err)
	}
	// 负版本号没有合法语义。
	if _, _, err := Merge(&Summary{Version: -1}, Increment{}, gen); !errors.Is(err, ErrInvalidParameter) {
		t.Errorf("负版本号应报参数错误，got %v", err)
	}
}

// 3.5.2 / Q3 记号集合规则叠加。
func TestSectionTokens(t *testing.T) {
	old := &Summary{Version: 0}
	inc := Increment{NewFacts: []Triple{
		{Entity: "文档", Attribute: "章节", Value: "第3.5.2节"},
		{Entity: "客户A", Attribute: "Q3销量", Value: "8万"},
	}}
	wantSet := map[string]struct{}{"2": {}, "3": {}, "3.5": {}, "8": {}}

	t.Run("两段叙述都通过（集合相等、顺序无关）", func(t *testing.T) {
		gen := &scriptedGenerator{responses: []scriptedResponse{
			{text: "客户A的Q3销量是8万、文档在第3.5.2节"},
		}}
		got, _, err := Merge(old, inc, gen)
		if err != nil {
			t.Fatalf("第一段叙述应通过: %v", err)
		}
		_ = got
		gen2 := &scriptedGenerator{responses: []scriptedResponse{
			{text: "文档在第3.5节和第2节、客户A的Q3销量8万"},
		}}
		if _, _, err := Merge(old, inc, gen2); err != nil {
			t.Fatalf("拆成 3.5 与 2 的叙述也应通过: %v", err)
		}
	})

	t.Run("缺少记号3不通过，三次后保真错误", func(t *testing.T) {
		gen := &scriptedGenerator{responses: []scriptedResponse{
			{text: "客户A三季度销量8万、文档第3.5.2节"},
			{text: "客户A三季度销量8万、文档第3.5.2节"},
			{text: "客户A三季度销量8万、文档第3.5.2节"},
		}}
		_, _, err := Merge(old, inc, gen)
		if !errors.Is(err, ErrFidelity) {
			t.Fatalf("err = %v, want ErrFidelity", err)
		}
		// 反馈在第一次失败后随第二次调用发出。
		fb := gen.calls[1].feedback
		if fb == nil {
			t.Fatal("第二次调用必须带反馈")
		}
		if !reflect.DeepEqual(fb.MissingTokens, []string{"3"}) {
			t.Errorf("缺少的记号 = %v, want [3]", fb.MissingTokens)
		}
		if len(fb.ExtraTokens) != 0 {
			t.Errorf("不应有多出的记号，got %v", fb.ExtraTokens)
		}
	})

	t.Run("应有记号集合核对", func(t *testing.T) {
		got := tokenSet("文档", "章节", "第3.5.2节", "客户A", "Q3销量", "8万")
		if !reflect.DeepEqual(got, wantSet) {
			t.Errorf("记号集合 = %v, want %v", got, wantSet)
		}
	})
}

// 确认状态本身也算变化：取值相同的更正把未确认事实转为已确认。
func TestConfirmationIsChange(t *testing.T) {
	old := &Summary{
		Version: 6,
		Facts:   []Fact{{Entity: "客户A", Attribute: "人数", Value: "40人", Confirmed: false}},
	}
	inc := Increment{Corrections: []Triple{
		{Entity: "客户A", Attribute: "人数", Value: "40人"},
	}}
	gen := &scriptedGenerator{responses: []scriptedResponse{
		{text: "客户A有40人"},
	}}
	got, report, err := Merge(old, inc, gen)
	if err != nil {
		t.Fatal(err)
	}
	if got.Version != 7 {
		t.Errorf("版本 = %d, want 7", got.Version)
	}
	f := findFact(got.Facts, Key{"客户A", "人数"})
	if !f.Confirmed || f.Value != "40人" {
		t.Errorf("事实 = %+v, 应已确认且取值不变", f)
	}
	if !reflect.DeepEqual(report.Corrected, []Key{{"客户A", "人数"}}) {
		t.Errorf("Corrected = %v", report.Corrected)
	}
	if gen.callCount() != 1 {
		t.Errorf("应请求一次叙述，got %d", gen.callCount())
	}

	// 同一个增量再合并一次：无变化，版本仍 7，不请求叙述。
	gen2 := &okGenerator{}
	got2, report2, err := Merge(got, inc, gen2)
	if err != nil {
		t.Fatal(err)
	}
	if got2 != got || got2.Version != 7 {
		t.Errorf("二次合并应无变化并返回同一对象")
	}
	if gen2.calls != 0 {
		t.Errorf("二次合并不应请求叙述")
	}
	if len(report2.Corrected) != 0 {
		t.Errorf("二次合并报告应无更正，got %v", report2.Corrected)
	}
}

// 重新生成时反馈内容：记号全对但缺实体名订单。
func TestRegenerationFeedback(t *testing.T) {
	inc := Increment{NewFacts: []Triple{
		{Entity: "订单", Attribute: "编号", Value: "20260115"},
		{Entity: "客户A", Attribute: "人数", Value: "40人"},
	}}
	gen := &scriptedGenerator{responses: []scriptedResponse{
		{text: "客户A有40人，编号20260115"}, // 记号对，缺实体名“订单”
		{text: "订单20260115，客户A40人"},  // 通过
	}}
	got, _, err := Merge(&Summary{Version: 1}, inc, gen)
	if err != nil {
		t.Fatal(err)
	}
	if got.Version != 2 {
		t.Errorf("版本 = %d, want 2", got.Version)
	}
	if gen.callCount() != 2 {
		t.Fatalf("应调用两次，got %d", gen.callCount())
	}
	fb := gen.calls[1].feedback
	if fb == nil {
		t.Fatal("第二次调用必须带反馈")
	}
	if len(fb.MissingTokens) != 0 {
		t.Errorf("缺少的记号应为空，got %v", fb.MissingTokens)
	}
	if len(fb.ExtraTokens) != 0 {
		t.Errorf("多出的记号应为空，got %v", fb.ExtraTokens)
	}
	if !reflect.DeepEqual(fb.MissingEntities, []string{"订单"}) {
		t.Errorf("缺少的实体名 = %v, want [订单]", fb.MissingEntities)
	}
	if got.Narrative != "订单20260115，客户A40人" {
		t.Errorf("叙述应取第二段，got %q", got.Narrative)
	}
}

// 叙述接口自己报错：原样返回，不留改动。
func TestGeneratorErrorPropagates(t *testing.T) {
	inc := Increment{NewFacts: []Triple{{Entity: "客户A", Attribute: "人数", Value: "40人"}}}
	gen := &scriptedGenerator{responses: []scriptedResponse{{err: errBoom}}}
	old := oldV3()
	got, _, err := Merge(old, inc, gen)
	if !errors.Is(err, errBoom) {
		t.Fatalf("err = %v, want errBoom", err)
	}
	if got != nil {
		t.Errorf("接口报错时不应返回摘要")
	}
	if !reflect.DeepEqual(old, oldV3()) {
		t.Errorf("旧摘要被修改")
	}
}

// 不修改传入的旧摘要，且同一旧摘要并发合并互不影响。
func TestNoMutationAndConcurrency(t *testing.T) {
	old := oldV3()
	inc := Increment{NewFacts: []Triple{{Entity: "客户A", Attribute: "人数", Value: "40人"}}}

	got, _, err := Merge(old, inc, &okGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(old, oldV3()) {
		t.Errorf("旧摘要被修改:\n%+v", old)
	}
	// 新摘要与旧摘要不共享底层切片。
	got.Facts[0].Value = "被篡改"
	if old.Facts[0].Value != "1,200箱" {
		t.Errorf("新旧摘要共享了底层数组")
	}

	const n = 50
	errs := make(chan error, n)
	done := make(chan *Summary, n)
	for i := 0; i < n; i++ {
		go func() {
			g := &okGenerator{}
			s, _, e := Merge(old, inc, g)
			if e != nil {
				errs <- e
				return
			}
			done <- s
		}()
	}
	for i := 0; i < n; i++ {
		select {
		case err := <-errs:
			t.Fatalf("并发合并出错: %v", err)
		case s := <-done:
			if s.Version != 4 {
				t.Errorf("版本 = %d, want 4", s.Version)
			}
		}
	}
	if !reflect.DeepEqual(old, oldV3()) {
		t.Errorf("并发合并后旧摘要被修改")
	}
}

// 更正列表同键多次出现，以后出现的为准。
func TestCorrectionsLastWins(t *testing.T) {
	inc := Increment{Corrections: []Triple{
		{Entity: "客户A", Attribute: "预算", Value: "10万元"},
		{Entity: "客户A", Attribute: "预算", Value: "11万元"},
	}}
	got, _, err := Merge(&Summary{Version: 0}, inc, &okGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	f := findFact(got.Facts, Key{"客户A", "预算"})
	if f.Value != "11万元" || !f.Confirmed {
		t.Errorf("预算 = %+v, want 11万元 已确认", f)
	}
}

// 先被拒绝、之后又被更正覆盖的值，仍出现在拒绝列表里。
func TestRejectedThenCorrectedStillRecorded(t *testing.T) {
	inc := Increment{
		NewFacts:    []Triple{{Entity: "客户A", Attribute: "预算", Value: "20万元"}},
		Corrections: []Triple{{Entity: "客户A", Attribute: "预算", Value: "18万元"}},
	}
	got, report, err := Merge(v4Summary(), inc, &okGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Rejected) != 1 || report.Rejected[0].Value != "20万元" {
		t.Fatalf("拒绝列表 = %v", report.Rejected)
	}
	if findFact(got.Facts, Key{"客户A", "预算"}).Value != "18万元" {
		t.Errorf("最终取值应为更正后的 18万元")
	}
}

// 旧摘要叙述为空是合法的，首次有变化的合并照常生成。
func TestEmptyNarrativeOnOldSummary(t *testing.T) {
	old := &Summary{Version: 0, Narrative: ""}
	inc := Increment{NewFacts: []Triple{{Entity: "客户A", Attribute: "人数", Value: "40人"}}}
	got, _, err := Merge(old, inc, &okGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	if got.Narrative == "" {
		t.Errorf("应生成叙述")
	}
}

// 叙述把 1,200 写成 1200：缺 1 和 200、多 1200，不通过；
// 第三段修正后提交。
func TestThousandsSeparatorFidelity(t *testing.T) {
	old := &Summary{Version: 1, Facts: []Fact{
		{Entity: "仓库", Attribute: "容量", Value: "1,200箱", Confirmed: false},
	}}
	inc := Increment{NewFacts: []Triple{{Entity: "客户A", Attribute: "人数", Value: "40人"}}}
	gen := &scriptedGenerator{responses: []scriptedResponse{
		{text: "仓库容量1200箱，客户A有40人"}, // 缺 1、200，多 1200
		{text: "仓库容量1200箱，客户A有40人"},
		{text: "仓库容量1,200箱，客户A有40人"}, // 通过
	}}
	got, _, err := Merge(old, inc, gen)
	if err != nil {
		t.Fatalf("第三段应通过: %v", err)
	}
	if got.Version != 2 {
		t.Errorf("版本 = %d, want 2", got.Version)
	}
	fb := gen.calls[1].feedback
	if !reflect.DeepEqual(fb.MissingTokens, []string{"1", "200"}) {
		t.Errorf("缺少的记号 = %v, want [1 200]", fb.MissingTokens)
	}
	if !reflect.DeepEqual(fb.ExtraTokens, []string{"1200"}) {
		t.Errorf("多出的记号 = %v, want [1200]", fb.ExtraTokens)
	}
}

// 12.5 与 12.50 字面不同：忠实改写精度也无法通过集合检查。
func TestTrailingZeroIsLiteral(t *testing.T) {
	old := &Summary{Version: 1, Facts: []Fact{
		{Entity: "客户A", Attribute: "预算", Value: "12.50万元", Confirmed: false},
	}}
	gen := &scriptedGenerator{responses: []scriptedResponse{
		{text: "客户A的预算为12.5万元"},
		{text: "客户A的预算为12.5万元"},
		{text: "客户A的预算为12.5万元"},
	}}
	_, _, err := Merge(old, Increment{}, gen)
	if err != nil {
		t.Fatalf("空增量不应进入叙述阶段: %v", err)
	}
	// 改为有变化的合并以驱动保真检查。
	inc := Increment{NewFacts: []Triple{{Entity: "客户A", Attribute: "人数", Value: "1人"}}}
	gen2 := &scriptedGenerator{responses: []scriptedResponse{
		{text: "客户A的预算为12.5万元，客户A的人数为1人"},
		{text: "客户A的预算为12.5万元，客户A的人数为1人"},
		{text: "客户A的预算为12.5万元，客户A的人数为1人"},
	}}
	_, _, err = Merge(old, inc, gen2)
	if !errors.Is(err, ErrFidelity) {
		t.Fatalf("err = %v, want ErrFidelity", err)
	}
	fb := gen2.calls[1].feedback
	if !reflect.DeepEqual(fb.MissingTokens, []string{"12.50"}) ||
		!reflect.DeepEqual(fb.ExtraTokens, []string{"12.5"}) {
		t.Errorf("反馈 = 缺%v 多%v，want 缺[12.50] 多[12.5]",
			fb.MissingTokens, fb.ExtraTokens)
	}
}

// 第二次尝试时接口报错：原样返回该错误，旧摘要不动。
func TestGeneratorFailsOnRetry(t *testing.T) {
	inc := Increment{NewFacts: []Triple{{Entity: "客户A", Attribute: "人数", Value: "40人"}}}
	gen := &scriptedGenerator{responses: []scriptedResponse{
		{text: "没有任何记号和实体"}, // 第一次不通过
		{err: errBoom},      // 重试时接口故障
	}}
	old := oldV3()
	got, _, err := Merge(old, inc, gen)
	if !errors.Is(err, errBoom) {
		t.Fatalf("err = %v, want errBoom", err)
	}
	if got != nil {
		t.Errorf("不应返回摘要")
	}
	if !reflect.DeepEqual(old, oldV3()) {
		t.Errorf("旧摘要被修改")
	}
}

// 旧摘要自身键重复：ValidateSummary 报损坏错误。
func TestValidateSummaryDetectsDuplicateAndMisorder(t *testing.T) {
	dup := &Summary{Facts: []Fact{
		{Entity: "客户A", Attribute: "人数", Value: "1"},
		{Entity: "客户A", Attribute: "人数", Value: "2"},
	}}
	if err := ValidateSummary(dup); !errors.Is(err, ErrCorrupt) {
		t.Errorf("键重复: err = %v, want ErrCorrupt", err)
	}
	misordered := &Summary{Facts: []Fact{
		{Entity: "客户B", Attribute: "x", Value: "1"},
		{Entity: "客户A", Attribute: "x", Value: "2"},
	}}
	if err := ValidateSummary(misordered); !errors.Is(err, ErrCorrupt) {
		t.Errorf("乱序: err = %v, want ErrCorrupt", err)
	}
	empty := &Summary{Facts: []Fact{{Entity: "", Attribute: "x", Value: "1"}}}
	if err := ValidateSummary(empty); !errors.Is(err, ErrInvalidParameter) {
		t.Errorf("空实体: err = %v, want ErrInvalidParameter", err)
	}
	if err := ValidateSummary(nil); !errors.Is(err, ErrInvalidParameter) {
		t.Errorf("nil: err = %v, want ErrInvalidParameter", err)
	}
	good := v4Summary()
	if err := ValidateSummary(good); err != nil {
		t.Errorf("合法摘要不应报错: %v", err)
	}
}

// 传给生成接口的是完整事实列表的副本，接口侧修改不影响合并结果。
func TestGeneratorCannotMutateFacts(t *testing.T) {
	gen := &mutatingGenerator{}
	got, _, err := Merge(oldV3(), Increment{
		NewFacts: []Triple{{Entity: "客户A", Attribute: "人数", Value: "40人"}},
	}, gen)
	if err != nil {
		t.Fatal(err)
	}
	f := findFact(got.Facts, Key{"仓库", "容量"})
	if f.Value != "1,200箱" {
		t.Errorf("生成接口对事实切片的修改泄漏到了结果: %+v", f)
	}
}

type mutatingGenerator struct{}

func (mutatingGenerator) Generate(facts []Fact, _ *Feedback) (string, error) {
	for i := range facts {
		facts[i].Value = "被接口篡改"
	}
	// 基于原始取值的固定叙述，仍能通过保真检查。
	return "仓库容量1,200箱，客户A人数40人，客户A预算12.50万元", nil
}

func findFact(facts []Fact, k Key) Fact {
	for _, f := range facts {
		if factKey(f) == k {
			return f
		}
	}
	return Fact{}
}
