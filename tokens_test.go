package summary

import "testing"

func TestExtractTokens(t *testing.T) {
	cases := []struct {
		in   string
		want []string
	}{
		{"12.50", []string{"12.50"}},
		{"12.5", []string{"12.5"}},
		{"12.", []string{"12"}},
		{"3.5.2", []string{"3.5", "2"}},
		{"1,200", []string{"1", "200"}},
		{"1,200箱", []string{"1", "200"}},
		{"第3.5.2节", []string{"3.5", "2"}},
		{"Q3", []string{"3"}},
		{"", nil},
		{"没有数字", nil},
		{"v1.2.3.4", []string{"1.2", "3.4"}},
		{"007", []string{"007"}},
		{".5", []string{"5"}},
		{"1..2", []string{"1", "2"}},
		{"12.50与12.5", []string{"12.50", "12.5"}},
	}
	for _, c := range cases {
		got := ExtractTokens(c.in)
		if !equalStrings(got, c.want) {
			t.Errorf("ExtractTokens(%q) = %v, want %v", c.in, got, c.want)
		}
	}
}

func TestTokenSetLiteralDifference(t *testing.T) {
	// 12.5 与 12.50 字面不同，集合不相等。
	a := tokenSet("12.50")
	b := tokenSet("12.5")
	if len(setDifference(a, b)) != 1 || len(setDifference(b, a)) != 1 {
		t.Fatalf("12.50 与 12.5 必须按字面视为不同记号")
	}
	// 集合比较与顺序无关。
	c := tokenSet("第3.5.2节", "Q3")
	want := map[string]struct{}{"3.5": {}, "2": {}, "3": {}}
	if len(c) != len(want) {
		t.Fatalf("got %v, want %v", c, want)
	}
	for k := range want {
		if _, ok := c[k]; !ok {
			t.Errorf("缺少记号 %q", k)
		}
	}
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
