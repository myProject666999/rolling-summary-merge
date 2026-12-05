# rolling-summary-merge

滚动摘要的事实合并库（Go 1.27，仅标准库）。调用方把旧摘要、本次增量和一个
叙述生成接口交给 `Merge`，库负责合并事实、生成叙述并对叙述做数字保真检查：
摘要里的每个数字记号都必须在事实表中找得到出处，事实表里的每个数字记号也
都必须在叙述中露面。

## 主要 API

| 符号 | 作用 |
| --- | --- |
| `Merge(old *Summary, inc Increment, gen Generator) (*Summary, Report, error)` | 合并一次增量，不修改旧摘要 |
| `Summary` / `Fact` / `Increment` / `Triple` | 摘要、事实、增量与三元组类型 |
| `Report` | 拒绝列表及本次新增/替换/更正的键（按字节序排列） |
| `Generator` | 叙述生成接口，测试可用固定应答替身实现 |
| `ExtractTokens(s string) []string` | 提取数字记号（连续 ASCII 数字，可带一个小数部分） |
| `Encode` / `Decode` | 摘要与字节互转，魔数 `RSUM` + 格式版本 1，往返字节一致 |
| `ValidateSummary(s *Summary) error` | 检查键唯一与排序不变量，供随机增量序列后调用 |

哨兵错误：`ErrInvalidParameter`、`ErrFidelity`、`ErrUnsupportedVersion`、
`ErrCorrupt`。叙述接口自身返回的错误由 `Merge` 原样透传。

## 文档

- [NOTES.md](NOTES.md)：设计说明，重点解释数字记号为什么按字面逐字比较。

## 测试

```sh
go test -race ./...
```

测试包含全部验收场景、编解码损坏样本、叙述保真反馈、并发不互相影响，以及
300 步随机增量序列的不变量检查。
