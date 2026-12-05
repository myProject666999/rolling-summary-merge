package summary

import "sort"

// isDigit 报告 b 是否为 ASCII 数字。只有 ASCII 数字参与记号识别，
// 全角数字等一律不算。
func isDigit(b byte) bool { return b >= '0' && b <= '9' }

// ExtractTokens 从字符串中提取全部数字记号。
//
// 数字记号指连续的 ASCII 数字，后面可以紧跟一个小数点和连续数字：
//   - "12.50" 是一个记号 "12.50"；
//   - 小数点后没有数字时该小数点不属于记号（"12." 只产生 "12"）；
//   - 记号之后再出现的小数点和数字另算，所以 "3.5.2" 产生 "3.5"、"2"；
//   - 逗号等非数字字符起到分隔作用，"1,200" 产生 "1"、"200"。
//
// 记号按出现顺序返回，保留原始字面，不做任何数值归一化。
func ExtractTokens(s string) []string {
	var tokens []string
	for i := 0; i < len(s); {
		if !isDigit(s[i]) {
			i++
			continue
		}
		start := i
		for i < len(s) && isDigit(s[i]) {
			i++
		}
		// 仅当小数点后紧跟至少一个数字时，小数部分才属于本记号。
		if i+1 < len(s) && s[i] == '.' && isDigit(s[i+1]) {
			i++ // 跳过小数点
			for i < len(s) && isDigit(s[i]) {
				i++
			}
		}
		tokens = append(tokens, s[start:i])
	}
	return tokens
}

// tokenSet 收集若干字符串中的全部数字记号，返回集合（去重后的 map）。
func tokenSet(texts ...string) map[string]struct{} {
	set := make(map[string]struct{})
	for _, t := range texts {
		for _, tok := range ExtractTokens(t) {
			set[tok] = struct{}{}
		}
	}
	return set
}

// setDifference 返回 a 中存在但 b 中不存在的、按字典序排列的键。
func setDifference(a, b map[string]struct{}) []string {
	var out []string
	for k := range a {
		if _, ok := b[k]; !ok {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}
