package summary

import (
	"errors"
	"fmt"
)

// scriptedGenerator 是叙述生成接口的测试替身：按脚本依次返回固定应答，
// 记录每次调用收到的事实与反馈。
type scriptedGenerator struct {
	responses []scriptedResponse
	calls     []genCall
}

type scriptedResponse struct {
	text string
	err  error
}

type genCall struct {
	facts    []Fact
	feedback *Feedback
}

func (g *scriptedGenerator) Generate(facts []Fact, feedback *Feedback) (string, error) {
	copied := append([]Fact(nil), facts...)
	g.calls = append(g.calls, genCall{facts: copied, feedback: feedback})
	if len(g.calls) > len(g.responses) {
		return "", fmt.Errorf("scriptedGenerator: 超出脚本应答次数（第 %d 次调用）", len(g.calls))
	}
	resp := g.responses[len(g.calls)-1]
	return resp.text, resp.err
}

func (g *scriptedGenerator) callCount() int { return len(g.calls) }

// okGenerator 总是返回一段能通过保真检查的叙述（直接拼接全部记号与实体名）。
type okGenerator struct {
	calls int
}

func (g *okGenerator) Generate(facts []Fact, _ *Feedback) (string, error) {
	g.calls++
	text := ""
	for _, f := range facts {
		text += f.Entity + "的" + f.Attribute + "为" + f.Value + "；"
	}
	return text, nil
}

var errBoom = errors.New("叙述生成接口故障")
