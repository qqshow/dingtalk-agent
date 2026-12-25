package pinyin

import "testing"

func TestMatches(t *testing.T) {
	for _, c := range []struct {
		title, q string
		want     bool
	}{
		{"张三丰", "zhangsanfeng", true},
		{"张三丰", "zsf", true},
		{"张三丰", "zhangs", true},
		{"张三丰", "sanf", true},
		{"张三丰", "zhs", true},
		{"张三丰", "Zhang San", true},
		{"张三丰", "zf", false}, // not consecutive
		{"张三丰", "lisi", false},
		{"单雄信", "shanxiongxin", true}, // 多音字
		{"单雄信", "danx", true},
		{"吕布", "lvbu", true},
		{"产品研发群2026", "cpyf", true},
		{"产品研发群2026", "qun2026", true},
		{"Project X", "proj", false}, // no Han: plain matching handles it
		{"张三", "张", false},           // not a pinyin query
		{"张三", "", false},
	} {
		if got := Matches(c.title, c.q); got != c.want {
			t.Errorf("Matches(%q, %q) = %v, want %v (syllables %v)", c.title, c.q, got, c.want, Syllables(c.title))
		}
	}
}
