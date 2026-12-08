package tool

import (
	"encoding/json"
	"regexp"
	"strings"
	"testing"
)

// cjk matches CJK ideographs, CJK punctuation and full-width forms.
var cjk = regexp.MustCompile(`[\x{3400}-\x{9FFF}\x{3000}-\x{303F}\x{FF00}-\x{FFEF}]`)

// 本分叉的运行期文案是中文：交互式 shell 工具向模型自述时必须是中文。
//
// 上游曾把这几段描述与报错整体翻成英文（c425109），合并时若照抄就让分叉
// 丢了本地化。这条测试把方向钉住：描述里必须出现中文，且不能只剩英文句子。
func TestShellToolDescriptionsAreChinese(t *testing.T) {
	open := NewShellOpen()
	if !strings.HasPrefix(open.Description(), "开一个持久 PTY 交互会话") ||
		!strings.Contains(open.Description(), "**一次性、非交互命令用 Bash**") ||
		!strings.Contains(open.Description(), `'msf6? >\s*$'`) {
		t.Fatalf("shell_open 的描述丢了中文: %q", open.Description())
	}
	for _, tl := range []CoreTool{open, NewShellSend(), NewShellRead(), NewShellClose(), NewShellList()} {
		schema, err := json.Marshal(tl.InputSchema())
		if err != nil {
			t.Fatal(err)
		}
		desc := tl.Description()
		if !cjk.MatchString(desc) {
			t.Errorf("%s: 描述里没有中文: %q", tl.Name(), desc)
		}
		if s := string(schema); strings.Contains(s, `"description"`) && !cjk.MatchString(s) {
			t.Errorf("%s: 参数说明里没有中文: %s", tl.Name(), s)
		}
	}
}

// 后台任务的通知也是中文：完成、失败、超输出、超内存四种都要带中文说明。
func TestTaskNotificationsAreChinese(t *testing.T) {
	m := &Manager{}
	for _, tc := range []struct {
		name string
		task *Task
		want string
	}{
		{"completed", &Task{Command: "make", Kind: KindBash, Status: TaskCompleted, ExitCode: 0},
			`Task "make" 已完成 (exit 0)。用 TaskOutput 或 Read 读取输出文件。`},
		{"failed", &Task{Command: "make", Kind: KindBash, Status: TaskFailed, ExitCode: 2},
			`Task "make" 失败 (exit 2)。用 TaskOutput 或 Read 读取输出文件。`},
		{"oversize", &Task{Command: "yes", Kind: KindBash, Status: TaskFailed, reason: terminateOversize},
			`Task "yes" 输出超过上限已被终止 (` + string(KindBash) + `)。`},
	} {
		got := m.notifFor(tc.task).Summary
		if got != tc.want {
			t.Errorf("%s: 通知 %q，期望 %q", tc.name, got, tc.want)
		}
		if !cjk.MatchString(got) {
			t.Errorf("%s: 通知里没有中文: %q", tc.name, got)
		}
	}
}
