// Package summary 实现滚动摘要的事实合并库。
//
// 摘要(Summary)由版本号、事实列表(Fact)和一段叙述组成。事实的键为
// 实体加属性，Merge 在不修改旧摘要的前提下合并一次增量，并通过叙述
// 生成接口获得新叙述，且对叙述做数字保真检查。
package summary

// Key 是事实的键，由实体与属性组成。
type Key struct {
	Entity    string
	Attribute string
}

// Fact 是一条事实：实体、属性、取值，以及是否被用户确认过。
type Fact struct {
	Entity    string
	Attribute string
	Value     string
	Confirmed bool
}

// Triple 是上游抽取的三元组，用于增量中的新事实与更正。
// 库本身不解析对话，只按字面处理这三个字符串。
type Triple struct {
	Entity    string
	Attribute string
	Value     string
}

// Increment 是一次合并的增量：新事实列表与更正列表。
type Increment struct {
	NewFacts    []Triple
	Corrections []Triple
}

// Summary 是滚动摘要：版本号、事实列表与叙述。叙述为空字符串是合法的，
// 表示尚未生成过叙述。
type Summary struct {
	Version   int
	Facts     []Fact
	Narrative string
}

// RejectedItem 是拒绝列表中的一项：被拒绝事实的键与取值。
type RejectedItem struct {
	Key   Key
	Value string
}

// Report 描述本次合并造成的影响。
//
// Rejected 为被拒绝的新事实；Added/Replaced/Corrected 分别是本次
// 新增、替换、更正的键，均按实体再按属性的 UTF-8 字节序排列。
// 没有变化的键不出现；同一个键既被新事实改动又被更正的，只记为更正。
type Report struct {
	Rejected  []RejectedItem
	Added     []Key
	Replaced  []Key
	Corrected []Key
}

// Feedback 是叙述保真检查失败后回带给叙述生成接口的反馈。
// MissingTokens/ExtraTokens 按字典序排列，MissingEntities 按字节序排列。
type Feedback struct {
	MissingTokens   []string
	ExtraTokens     []string
	MissingEntities []string
}

// Generator 是叙述生成接口。第一次生成时 feedback 为 nil；
// 保真检查不通过时携带 Feedback 重新生成，最多调用三次。
type Generator interface {
	Generate(facts []Fact, feedback *Feedback) (string, error)
}
