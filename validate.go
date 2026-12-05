package summary

// ValidateSummary 检查摘要的事实是否满足两项不变量：
// 键（实体+属性）唯一，且事实按实体、再按属性的 UTF-8 字节序排列。
// 另外实体、属性、取值均不允许为空串。满足返回 nil，否则返回带说明的
// ErrCorrupt（键冲突、乱序）或 ErrInvalidParameter（空串）。
//
// 供调用方在随机增量序列等场景下对任意摘要做完整性检查。
func ValidateSummary(s *Summary) error {
	if s == nil {
		return ErrInvalidParameter
	}
	for i, f := range s.Facts {
		if f.Entity == "" || f.Attribute == "" || f.Value == "" {
			return ErrInvalidParameter
		}
		if i > 0 {
			prev := Key{s.Facts[i-1].Entity, s.Facts[i-1].Attribute}
			cur := Key{f.Entity, f.Attribute}
			// 相等即键重复；prev > cur 即乱序。两者都属损坏。
			if !keyLess(prev, cur) {
				return ErrCorrupt
			}
		}
	}
	return nil
}
