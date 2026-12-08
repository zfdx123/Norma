package noaadapter

import (
	"context"

	"github.com/zfdx123/Norma/compaction"
	"github.com/zfdx123/Norma/llm"
)

// Compactor adapts a Session to the harness's context-manager interfaces.
//
// It satisfies harness.Compactor and harness.ContextView. Implementing the
// latter is what takes over request construction from llm.MessagesForAPI.
type Compactor struct {
	sess *Session
	// overflow tracks what a prompt-too-long error taught us.
	overflow overflowState
}

// Pre is a no-op on the history.
//
// The built-in compaction rewrites messages here; noa must not. Message
// identity is a content hash over the stored text, and a rewrite would change
// every id derived from it, invalidating every ref the model holds.
func (c *Compactor) Pre(_ context.Context, msgs []llm.Message, lastInputTokens int) []llm.Message {
	if lastInputTokens > 0 {
		c.sess.noteProviderTokens(lastInputTokens)
	}
	return msgs
}

// View builds the request's message array.
func (c *Compactor) View(_ context.Context, msgs []llm.Message) []llm.Message {
	return c.sess.View(msgs)
}

// IsOverflow reports whether err is a context-overflow rejection. The built-in
// compaction already recognises every provider's phrasing, so the detection is
// borrowed rather than duplicated.
//
// The rejection also names the provider's real window, which is often smaller
// than the configured one, and this is the only place the error is available —
// Reactive receives just the message array. So the figure is mined here and
// remembered: arming the valve then builds the next view to the window the
// provider actually enforces instead of to the one it just rejected.
//
// 上游 d097665 有一份等价实现（`learn(ParseOverflowWindow(...))`，不带守卫）。
// 两者对任何非 nil 错误的行为完全一致——learn 自己会忽略非正值，compaction 的
// IsOverflow(nil) 返回 false，所以上游那份也不会对 nil 取 Error()。保留这一份是
// 因为 nil 短路写在调用点、非正值不进入解析之后的路径，读的人不用跳两跳去确认。
func (c *Compactor) IsOverflow(err error) bool {
	if err == nil || !compaction.New(compaction.Config{}, nil).IsOverflow(err) {
		return false
	}
	if w := ParseOverflowWindow(err.Error()); w > 0 {
		c.overflow.learn(w)
	}
	return true
}

// Reactive recovers from a prompt-too-long error.
//
// noa cannot ask the model to compress here — the model is not in the loop at
// this point. What it can do is arm the mechanical valve and VERIFY the result:
// returning true without actually shrinking the view would produce a
// 413 → retry → 413 loop, which is worse than a clean failure. So the view is
// rebuilt and measured, and false is returned if it did not shrink.
func (c *Compactor) Reactive(ctx context.Context, msgs []llm.Message) ([]llm.Message, bool) {
	// Compare against the array the provider actually rejected, not the raw
	// projection. The projection is always larger than the sent view, so
	// measuring against it would show progress on every attempt and never admit
	// that arming changed nothing.
	before := c.sess.sentTokens()

	c.overflow.arm(c.sess.Config().ModelContextLimit)
	floor := c.overflow.armedFloor()
	c.sess.setEmergencyFloor(floor)

	after := estimateMessages(c.View(ctx, msgs))

	shrank := before == 0 || after < before
	fits := floor == 0 || after <= floor
	if !shrank || !fits {
		// Nothing more to give. Returning true here would promise a smaller
		// request that is not smaller, and the loop would retry into the same
		// rejection indefinitely; a clean prompt-too-long is the better outcome.
		c.sess.setEmergencyFloor(0)
		c.overflow.disarm()
		return msgs, false
	}
	return msgs, true
}

// estimateMessages sizes a rebuilt request.
func estimateMessages(msgs []llm.Message) int {
	total := 0
	for _, m := range msgs {
		for _, b := range m.Content {
			total += len(b.Text) / 4
			total += len(b.Thinking) / 4
			total += len(b.Input) / 4
			for _, inner := range b.Content {
				total += len(inner.Text) / 4
			}
		}
	}
	return total
}
