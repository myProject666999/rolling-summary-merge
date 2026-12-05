package summary

import (
	"bytes"
	"encoding/binary"
)

// 编码格式（全部整数为大端）：
//
//	魔数       4 字节，固定 "RSUM"
//	格式版本   1 字节，当前为 formatVersion
//	摘要版本   uint64
//	叙述       长度前缀字符串（uint32 长度 + UTF-8 字节）
//	事实数量   uint64
//	事实[]     每条为 实体、属性、取值 三个长度前缀字符串，
//	           后跟 1 字节确认标记（0/1）
//
// 该格式是确定性的：解码后再编码得到的字节与原字节完全一致。
const (
	magic         = "RSUM"
	formatVersion = byte(1)
)

// Encode 把摘要编码成字节。编码不改变摘要内容，已确认标记随事实保留。
func Encode(s *Summary) ([]byte, error) {
	if s == nil {
		return nil, ErrInvalidParameter
	}
	buf := new(bytes.Buffer)
	buf.WriteString(magic)
	buf.WriteByte(formatVersion)
	if err := binary.Write(buf, binary.BigEndian, uint64(s.Version)); err != nil {
		return nil, err
	}
	if err := writeString(buf, s.Narrative); err != nil {
		return nil, err
	}
	if err := binary.Write(buf, binary.BigEndian, uint64(len(s.Facts))); err != nil {
		return nil, err
	}
	for _, f := range s.Facts {
		if err := writeString(buf, f.Entity); err != nil {
			return nil, err
		}
		if err := writeString(buf, f.Attribute); err != nil {
			return nil, err
		}
		if err := writeString(buf, f.Value); err != nil {
			return nil, err
		}
		confirmed := byte(0)
		if f.Confirmed {
			confirmed = 1
		}
		buf.WriteByte(confirmed)
	}
	return buf.Bytes(), nil
}

func writeString(buf *bytes.Buffer, s string) error {
	if len(s) > 0xffffffff {
		return ErrInvalidParameter
	}
	if err := binary.Write(buf, binary.BigEndian, uint32(len(s))); err != nil {
		return err
	}
	buf.WriteString(s)
	return nil
}

// Decode 按编码格式还原摘要。
//
// 检查顺序固定为先魔数、再格式版本、最后其余内容：
//   - 魔数错误：ErrCorrupt；
//   - 魔数正确但格式版本更高：ErrUnsupportedVersion；
//   - 内容被截断、事实键重复、事实未按规定顺序排列、确认标记非法：ErrCorrupt。
func Decode(data []byte) (*Summary, error) {
	r := bytes.NewReader(data)

	var header [len(magic) + 1]byte
	if n, err := r.Read(header[:]); err != nil || n != len(header) {
		return nil, ErrCorrupt
	}
	if string(header[:len(magic)]) != magic {
		return nil, ErrCorrupt
	}
	if header[len(magic)] != formatVersion {
		// 魔数正确：版本不匹配优先按版本错误处理（即使后面内容被截断）。
		return nil, ErrUnsupportedVersion
	}

	var versionU uint64
	if err := binary.Read(r, binary.BigEndian, &versionU); err != nil {
		return nil, ErrCorrupt
	}
	narrative, err := readString(r)
	if err != nil {
		return nil, ErrCorrupt
	}
	var count uint64
	if err := binary.Read(r, binary.BigEndian, &count); err != nil {
		return nil, ErrCorrupt
	}
	// 每条事实至少 13 字节（三个 4 字节长度前缀 + 1 字节确认标记），
	// 提前拦截超大数量，避免恶意前缀导致巨量分配。
	const minRecordSize = 13
	if count > uint64(r.Len())/minRecordSize {
		return nil, ErrCorrupt
	}

	facts := make([]Fact, 0, count)
	seen := make(map[Key]struct{}, count)
	var prev Key
	havePrev := false
	for i := uint64(0); i < count; i++ {
		entity, err := readString(r)
		if err != nil {
			return nil, ErrCorrupt
		}
		attribute, err := readString(r)
		if err != nil {
			return nil, ErrCorrupt
		}
		value, err := readString(r)
		if err != nil {
			return nil, ErrCorrupt
		}
		confirmedByte, err := r.ReadByte()
		if err != nil {
			return nil, ErrCorrupt
		}
		if entity == "" || attribute == "" || value == "" {
			return nil, ErrCorrupt
		}
		if confirmedByte != 0 && confirmedByte != 1 {
			return nil, ErrCorrupt
		}
		k := Key{entity, attribute}
		if _, dup := seen[k]; dup {
			return nil, ErrCorrupt
		}
		seen[k] = struct{}{}
		if havePrev && !keyLess(prev, k) {
			return nil, ErrCorrupt
		}
		prev, havePrev = k, true
		facts = append(facts, Fact{
			Entity:    entity,
			Attribute: attribute,
			Value:     value,
			Confirmed: confirmedByte == 1,
		})
	}
	// 正常编码之后再追加字节属于损坏：所有声明的内容读完后必须恰好耗尽。
	if r.Len() != 0 {
		return nil, ErrCorrupt
	}

	return &Summary{
		Version:   int(versionU),
		Facts:     facts,
		Narrative: narrative,
	}, nil
}

func readString(r *bytes.Reader) (string, error) {
	var length uint32
	if err := binary.Read(r, binary.BigEndian, &length); err != nil {
		return "", err
	}
	// 声明长度超过剩余字节必然是截断/伪造，先拦截再分配。
	if int64(length) > int64(r.Len()) {
		return "", ErrCorrupt
	}
	buf := make([]byte, length)
	if n, err := r.Read(buf); err != nil || n != int(length) {
		return "", ErrCorrupt
	}
	return string(buf), nil
}
