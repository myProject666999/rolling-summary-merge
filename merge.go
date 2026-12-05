package summary

import (
	"sort"
	"strings"
)

// keyLess 按实体、再按属性的 UTF-8 字节序比较两个键。
// Go 的字符串比较本身就是逐字节比较，UTF-8 编码下恰好满足要求：
// 例如 "客户a" 排在 "客户A" 之后（小写字母字节更大），
// "客户10" 排在 "客户9" 之前（按字节而非数值）。
func keyLess(a, b Key) bool {
	if a.Entity != b.Entity {
		return a.Entity < b.Entity
	}
	return a.Attribute < b.Attribute
}

func sortKeys(keys []Key) {
	sort.SliceStable(keys, func(i, j int) bool { return keyLess(keys[i], keys[j]) })
}

func sortFacts(facts []Fact) {
	sort.SliceStable(facts, func(i, j int) bool {
		return keyLess(Key{facts[i].Entity, facts[i].Attribute},
			Key{facts[j].Entity, facts[j].Attribute})
	})
}

// validateTriple 检查三元组（以及事实）的实体、属性、取值均非空串。
func validateTriple(entity, attribute, value string) bool {
	return entity != "" && attribute != "" && value != ""
}

// dedupeTriples 把三元组列表按键去重，同一键以后出现的为准。
// 返回的切片保持各键“最后一次出现”的相对顺序。
func dedupeTriples(triples []Triple) []Triple {
	seen := make(map[Key]struct{}, len(triples))
	keys := make([]Key, 0, len(triples))
	for _, t := range triples {
		k := Key{t.Entity, t.Attribute}
		if _, ok := seen[k]; !ok {
			seen[k] = struct{}{}
			keys = append(keys, k)
		}
	}
	// 重新扫描取每个键最后一次出现的值。
	last := make(map[Key]Triple, len(keys))
	for _, t := range triples {
		last[Key{t.Entity, t.Attribute}] = t
	}
	out := make([]Triple, 0, len(keys))
	for _, k := range keys {
		out = append(out, last[k])
	}
	return out
}

// Merge 把 inc 合并进 old，通过 gen 生成新叙述，返回新摘要与报告。
//
// Merge 不修改 old（包括其 Facts 切片与元素），任何失败都原样返回错误，
// 不留下任何改动。参数非法时返回 ErrInvalidParameter；叙述生成接口自身
// 报错时原样返回该错误；三次叙述均未通过保真检查时返回 ErrFidelity。
func Merge(old *Summary, inc Increment, gen Generator) (*Summary, Report, error) {
	var report Report
	if old == nil || gen == nil {
		return nil, report, ErrInvalidParameter
	}
	if old.Version < 0 {
		return nil, report, ErrInvalidParameter
	}
	// 先做全部参数校验：任何空串都会让整个 Merge 失败，
	// 增量里已处理的部分也不能残留——因此在触碰任何状态之前校验。
	for _, f := range old.Facts {
		if !validateTriple(f.Entity, f.Attribute, f.Value) {
			return nil, Report{}, ErrInvalidParameter
		}
	}
	for _, t := range inc.NewFacts {
		if !validateTriple(t.Entity, t.Attribute, t.Value) {
			return nil, Report{}, ErrInvalidParameter
		}
	}
	for _, t := range inc.Corrections {
		if !validateTriple(t.Entity, t.Attribute, t.Value) {
			return nil, Report{}, ErrInvalidParameter
		}
	}

	// 深拷贝旧事实到 map，保证 old 不被修改、并发合并互不影响。
	facts := make(map[Key]Fact, len(old.Facts))
	for _, f := range old.Facts {
		k := Key{f.Entity, f.Attribute}
		facts[k] = Fact{Entity: f.Entity, Attribute: f.Attribute, Value: f.Value, Confirmed: f.Confirmed}
	}

	rejected := []RejectedItem{}
	added := []Key{}
	replaced := []Key{}
	corrected := []Key{}
	changed := false

	// 同一键在新事实列表中多次出现时，以后出现的为准，只有它参与判定。
	newFacts := dedupeTriples(inc.NewFacts)

	// 第一阶段：新事实。是否被拒绝按合并之前的状态判定。
	for _, t := range newFacts {
		k := Key{t.Entity, t.Attribute}
		existing, ok := facts[k]
		switch {
		case !ok:
			// 键不存在则新增，未确认。
			facts[k] = Fact{Entity: t.Entity, Attribute: t.Attribute, Value: t.Value, Confirmed: false}
			added = append(added, k)
			changed = true
		case existing.Value == t.Value:
			// 键已存在且取值相同，没有变化（确认状态也不变）。
		case existing.Confirmed:
			// 旧事实已确认：新事实被拒绝，记录键与被拒绝的取值。
			// 即使稍后同一键又被更正覆盖，这条拒绝仍然保留。
			rejected = append(rejected, RejectedItem{Key: k, Value: t.Value})
		default:
			// 取值不同且旧事实未确认：用新值替换，仍未确认。
			facts[k] = Fact{Entity: t.Entity, Attribute: t.Attribute, Value: t.Value, Confirmed: false}
			replaced = append(replaced, k)
			changed = true
		}
	}

	// 第二阶段：更正，在新事实处理完之后应用。同一键多次更正以后者为准。
	corrections := dedupeTriples(inc.Corrections)
	for _, t := range corrections {
		k := Key{t.Entity, t.Attribute}
		existing, ok := facts[k]
		if !ok {
			// 键不存在：新增一条已确认事实，版本加 1。
			facts[k] = Fact{Entity: t.Entity, Attribute: t.Attribute, Value: t.Value, Confirmed: true}
			corrected = append(corrected, k)
			changed = true
			continue
		}
		if existing.Confirmed && existing.Value == t.Value {
			// 取值与已确认的现状相同：没有变化。
			continue
		}
		// 取值不同（无论旧事实是否确认），或取值相同但旧事实尚未确认：
		// 直接改成给定值并标记为已确认，都算一次更正、一次变化。
		facts[k] = Fact{Entity: t.Entity, Attribute: t.Attribute, Value: t.Value, Confirmed: true}
		corrected = append(corrected, k)
		changed = true
	}

	// 同一个键既被新事实改动又被更正的，只记为更正。
	correctionSet := make(map[Key]struct{}, len(corrected))
	for _, k := range corrected {
		correctionSet[k] = struct{}{}
	}
	filteredAdded := added[:0]
	for _, k := range added {
		if _, isCorrected := correctionSet[k]; !isCorrected {
			filteredAdded = append(filteredAdded, k)
		}
	}
	added = filteredAdded
	filteredReplaced := replaced[:0]
	for _, k := range replaced {
		if _, isCorrected := correctionSet[k]; !isCorrected {
			filteredReplaced = append(filteredReplaced, k)
		}
	}
	replaced = filteredReplaced

	sortKeys(added)
	sortKeys(replaced)
	sortKeys(corrected)
	// 拒绝列表项携带取值，按键排序即可（键已唯一）。
	sort.SliceStable(rejected, func(i, j int) bool { return keyLess(rejected[i].Key, rejected[j].Key) })

	report = Report{
		Rejected:  rejected,
		Added:     added,
		Replaced:  replaced,
		Corrected: corrected,
	}

	// 本次增量没有造成任何事实变化：返回旧摘要，版本不变，
	// 不请求叙述生成接口，报告里只有拒绝列表。
	if !changed {
		return old, report, nil
	}

	// 有变化：版本号加 1，事实按实体、再按属性的 UTF-8 字节序排列，
	// 把完整事实列表交给叙述生成接口。
	sortedFacts := make([]Fact, 0, len(facts))
	for _, f := range facts {
		sortedFacts = append(sortedFacts, f)
	}
	sortFacts(sortedFacts)

	// 应有集合：全部事实的实体、属性、取值中出现的数字记号。
	expectedTokens := make(map[string]struct{})
	expectedEntities := make([]string, 0, len(sortedFacts))
	entitySeen := make(map[string]struct{})
	for _, f := range sortedFacts {
		for _, tok := range ExtractTokens(f.Entity) {
			expectedTokens[tok] = struct{}{}
		}
		for _, tok := range ExtractTokens(f.Attribute) {
			expectedTokens[tok] = struct{}{}
		}
		for _, tok := range ExtractTokens(f.Value) {
			expectedTokens[tok] = struct{}{}
		}
		if _, ok := entitySeen[f.Entity]; !ok {
			entitySeen[f.Entity] = struct{}{}
			expectedEntities = append(expectedEntities, f.Entity)
		}
	}
	sort.Strings(expectedEntities)

	var narrative string
	var feedback *Feedback
	for attempt := 0; attempt < 3; attempt++ {
		n, err := gen.Generate(append([]Fact(nil), sortedFacts...), feedback)
		if err != nil {
			// 接口自己报错：原样返回，不留下任何改动。
			return nil, report, err
		}
		actualTokens := tokenSet(n)
		missingTokens := setDifference(expectedTokens, actualTokens)
		extraTokens := setDifference(actualTokens, expectedTokens)
		missingEntities := missingEntityNames(expectedEntities, n)
		if len(missingTokens) == 0 && len(extraTokens) == 0 && len(missingEntities) == 0 {
			narrative = n
			break
		}
		if attempt == 2 {
			// 三次都不通过：保真错误，旧摘要保持原样。
			return nil, report, ErrFidelity
		}
		feedback = &Feedback{
			MissingTokens:   missingTokens,
			ExtraTokens:     extraTokens,
			MissingEntities: missingEntities,
		}
	}

	return &Summary{
		Version:   old.Version + 1,
		Facts:     sortedFacts,
		Narrative: narrative,
	}, report, nil
}

// missingEntityNames 返回 facts 中没有作为子串出现在叙述里的实体名，
// 按字节序排列。
func missingEntityNames(entities []string, narrative string) []string {
	var out []string
	for _, e := range entities {
		if !strings.Contains(narrative, e) {
			out = append(out, e)
		}
	}
	sort.Strings(out)
	return out
}
