package summary

import (
	"bytes"
	"encoding/binary"
	"errors"
	"reflect"
	"testing"
)

func TestEncodeDecodeRoundTrip(t *testing.T) {
	cases := []*Summary{
		{Version: 0, Facts: []Fact{}, Narrative: ""},
		{Version: 1, Facts: []Fact{}, Narrative: "只有叙述"},
		v4Summary(),
		oldV3(),
		{
			Version:   255,
			Narrative: "含中文与 12.50、1,200 记号",
			Facts: []Fact{
				{Entity: "客户A", Attribute: "x", Value: "2", Confirmed: true},
				{Entity: "客户a", Attribute: "x", Value: "1", Confirmed: false},
			},
		},
	}
	for i, s := range cases {
		data, err := Encode(s)
		if err != nil {
			t.Fatalf("case %d Encode: %v", i, err)
		}
		decoded, err := Decode(data)
		if err != nil {
			t.Fatalf("case %d Decode: %v", i, err)
		}
		if !reflect.DeepEqual(decoded, s) {
			t.Errorf("case %d 往返不一致:\n got %+v\nwant %+v", i, decoded, s)
		}
		// 解码后再编码，字节必须一模一样。
		data2, err := Encode(decoded)
		if err != nil {
			t.Fatalf("case %d 二次 Encode: %v", i, err)
		}
		if !bytes.Equal(data, data2) {
			t.Errorf("case %d 重新编码字节不一致", i)
		}
		if err := ValidateSummary(decoded); err != nil {
			t.Errorf("case %d 解码结果未通过校验: %v", i, err)
		}
	}
}

func TestDecodeErrors(t *testing.T) {
	good, err := Encode(v4Summary())
	if err != nil {
		t.Fatal(err)
	}

	t.Run("魔数不对", func(t *testing.T) {
		bad := append([]byte(nil), good...)
		bad[0] = 'X'
		// 同时把版本字节改成 2：魔数错误优先，返回损坏错误。
		bad[4] = 2
		if _, err := Decode(bad); !errors.Is(err, ErrCorrupt) {
			t.Errorf("err = %v, want ErrCorrupt", err)
		}
	})

	t.Run("更高格式版本优先于截断", func(t *testing.T) {
		bad := append([]byte(nil), good...)
		bad[4] = 2
		bad = bad[:len(bad)-5] // 删掉末尾几个字节
		if _, err := Decode(bad); !errors.Is(err, ErrUnsupportedVersion) {
			t.Errorf("err = %v, want ErrUnsupportedVersion", err)
		}
	})

	t.Run("正常编码后追加一个字节", func(t *testing.T) {
		bad := append(append([]byte(nil), good...), 0)
		if _, err := Decode(bad); !errors.Is(err, ErrCorrupt) {
			t.Errorf("err = %v, want ErrCorrupt", err)
		}
	})

	t.Run("截断", func(t *testing.T) {
		for _, cut := range [][]byte{
			good[:3], good[:4], good[:5], good[:10],
			good[:len(good)-1],
		} {
			if _, err := Decode(cut); !errors.Is(err, ErrCorrupt) {
				t.Errorf("截断长度 %d: err = %v, want ErrCorrupt", len(cut), err)
			}
		}
	})

	t.Run("事实键重复", func(t *testing.T) {
		dup := &Summary{Version: 1, Facts: []Fact{
			{Entity: "客户A", Attribute: "人数", Value: "1", Confirmed: false},
			{Entity: "客户A", Attribute: "人数", Value: "2", Confirmed: true},
		}}
		// 手工构造非法编码（Encode 不负责校验顺序）。
		data := mustEncodeRaw(t, dup)
		if _, err := Decode(data); !errors.Is(err, ErrCorrupt) {
			t.Errorf("err = %v, want ErrCorrupt", err)
		}
	})

	t.Run("事实乱序", func(t *testing.T) {
		misordered := &Summary{Version: 1, Facts: []Fact{
			{Entity: "客户B", Attribute: "x", Value: "1", Confirmed: false},
			{Entity: "客户A", Attribute: "x", Value: "2", Confirmed: false},
		}}
		data := mustEncodeRaw(t, misordered)
		if _, err := Decode(data); !errors.Is(err, ErrCorrupt) {
			t.Errorf("err = %v, want ErrCorrupt", err)
		}
	})

	t.Run("空输入", func(t *testing.T) {
		if _, err := Decode(nil); !errors.Is(err, ErrCorrupt) {
			t.Errorf("err = %v, want ErrCorrupt", err)
		}
	})

	t.Run("伪造的超大长度/数量前缀不导致 panic", func(t *testing.T) {
		// 字符串长度前缀声称 4GB，实际没有内容。
		fakeLen := append([]byte(magic), formatVersion)
		fakeLen = binary.BigEndian.AppendUint64(fakeLen, 1) // 摘要版本
		fakeLen = binary.BigEndian.AppendUint32(fakeLen, 0xffffffff)
		if _, err := Decode(fakeLen); !errors.Is(err, ErrCorrupt) {
			t.Errorf("超长字符串: err = %v, want ErrCorrupt", err)
		}
		// 事实数量声称极大。
		fakeCount := append([]byte(magic), formatVersion)
		fakeCount = binary.BigEndian.AppendUint64(fakeCount, 1)
		fakeCount = binary.BigEndian.AppendUint32(fakeCount, 0) // 空叙述
		fakeCount = binary.BigEndian.AppendUint64(fakeCount, 0xffffffffffffffff)
		if _, err := Decode(fakeCount); !errors.Is(err, ErrCorrupt) {
			t.Errorf("超大事实数量: err = %v, want ErrCorrupt", err)
		}
	})

	t.Run("确认标记不丢", func(t *testing.T) {
		s := &Summary{Version: 1, Facts: []Fact{
			{Entity: "e", Attribute: "a", Value: "v", Confirmed: true},
		}}
		data, _ := Encode(s)
		got, err := Decode(data)
		if err != nil {
			t.Fatal(err)
		}
		if !got.Facts[0].Confirmed {
			t.Errorf("已确认标记丢失")
		}
	})

	t.Run("非法确认标记", func(t *testing.T) {
		s := &Summary{Version: 1, Facts: []Fact{
			{Entity: "e", Attribute: "a", Value: "v", Confirmed: false},
		}}
		data, _ := Encode(s)
		data[len(data)-1] = 9 // 确认标记只允许 0/1
		if _, err := Decode(data); !errors.Is(err, ErrCorrupt) {
			t.Errorf("err = %v, want ErrCorrupt", err)
		}
	})

	t.Run("Encode(nil) 返回参数错误", func(t *testing.T) {
		if _, err := Encode(nil); !errors.Is(err, ErrInvalidParameter) {
			t.Errorf("err = %v, want ErrInvalidParameter", err)
		}
	})
}

// mustEncodeRaw 用 Encode 编码一个可能不满足排序/唯一约束的摘要，
// 仅用于构造损坏样本（Encode 本身不做语义校验）。
func mustEncodeRaw(t *testing.T, s *Summary) []byte {
	t.Helper()
	data, err := Encode(s)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// 编码→解码→再合并，与直接合并的结果编码后必须一模一样。
func TestEncodeDecodeMergeEquivalence(t *testing.T) {
	inc := Increment{
		NewFacts: []Triple{
			{Entity: "客户A", Attribute: "人数", Value: "40人"},
			{Entity: "订单", Attribute: "编号", Value: "20260115"},
		},
		Corrections: []Triple{{Entity: "客户A", Attribute: "预算", Value: "15.5万元"}},
	}
	direct, _, err := Merge(oldV3(), inc, &okGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := Encode(oldV3())
	if err != nil {
		t.Fatal(err)
	}
	roundTripped, err := Decode(raw)
	if err != nil {
		t.Fatal(err)
	}
	indirect, _, err := Merge(roundTripped, inc, &okGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	directBytes, err := Encode(direct)
	if err != nil {
		t.Fatal(err)
	}
	indirectBytes, err := Encode(indirect)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(directBytes, indirectBytes) {
		t.Errorf("两条路径的编码结果不一致")
	}
}
