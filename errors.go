package summary

import "errors"

// 库对外暴露的哨兵错误。
var (
	// ErrInvalidParameter 表示参数非法（空串、nil 指针等）。
	ErrInvalidParameter = errors.New("summary: invalid parameter")
	// ErrFidelity 表示叙述连续三次未通过数字保真检查。
	ErrFidelity = errors.New("summary: narrative fidelity check failed")
	// ErrUnsupportedVersion 表示解码遇到更高的格式版本。
	ErrUnsupportedVersion = errors.New("summary: unsupported encoding format version")
	// ErrCorrupt 表示编码内容损坏（魔数错误、截断、顺序/键冲突等）。
	ErrCorrupt = errors.New("summary: corrupt encoding")
)
