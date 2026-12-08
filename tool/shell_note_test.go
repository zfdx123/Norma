package tool

import (
	"strconv"
	"strings"
	"testing"
)

// dispatch 模式的完成通知是给人看的中文：waitComplete 返回的原因词必须翻成
// 中文，一个英文 token 都不能漏进通知正文。
func TestInteractiveDoneLabelIsChinese(t *testing.T) {
	for _, tc := range []struct{ by, want string }{
		{"quiet", "输出静默"},
		{"prompt", "命中提示符"},
		{"sentinel", "命中标记"},
		{"timeout", "等待超时"},
		{"exited", "进程已退出"},
	} {
		if got := interactiveDoneLabel(tc.by); got != tc.want {
			t.Errorf("interactiveDoneLabel(%q) = %q, 期望 %q", tc.by, got, tc.want)
		}
	}
	// 未知原因也要落在中文框架里，原始 token 留在括号里便于排查。
	got := interactiveDoneLabel("brand-new-reason")
	if !strings.Contains(got, "brand-new-reason") || !strings.Contains(got, "原因未知") {
		t.Errorf("未知原因 %q 没有套上中文框架: %q", "brand-new-reason", got)
	}
}

// 通知正文用中文原因词，并且原样带上会话 id、命令与输出尾部。
func TestDispatchNoteIsChinese(t *testing.T) {
	note := dispatchNote("sess-1", "python3 lab.py", "quiet", "hello\n")
	if !strings.Contains(note, "输出静默") {
		t.Fatalf("通知里没有中文原因: %q", note)
	}
	for _, leak := range []string{"quiet", "prompt", "sentinel", "timeout", "exited"} {
		if strings.Contains(note, leak) {
			t.Errorf("通知里漏出英文原因词 %q: %q", leak, note)
		}
	}
	for _, want := range []string{"sess-1", "python3 lab.py", "hello"} {
		if !strings.Contains(note, want) {
			t.Errorf("通知里缺少 %q: %q", want, note)
		}
	}
}

// 监听模式的会话结束通知与 dispatch 走同一套状态判定：崩溃退出必须标失败，
// 不能像原来那样固定 completed。通知正文仍是中文并带上退出码。
func TestMonitorExitNoteStatusFollowsExitCode(t *testing.T) {
	zero, three := 0, 3
	for _, tc := range []struct {
		name string
		exit *int
		want TaskStatus
	}{
		{"exited 0", &zero, TaskCompleted},
		{"exited 3", &three, TaskFailed},
		{"exit unknown", nil, TaskCompleted},
	} {
		s := &ptySession{id: "mon-1", command: "tail -f app.log", exitCode: tc.exit}
		status, summary := monitorExitNote(s, "tail\n")
		if status != tc.want {
			t.Errorf("%s: 状态 = %q，期望 %q", tc.name, status, tc.want)
		}
		if !strings.Contains(summary, "监听会话 mon-1") || !strings.Contains(summary, "已结束(exit") {
			t.Errorf("%s: 通知格式变了: %q", tc.name, summary)
		}
		wantExit := "?"
		if tc.exit != nil {
			wantExit = strconv.Itoa(*tc.exit)
		}
		if !strings.Contains(summary, "exit "+wantExit) {
			t.Errorf("%s: 通知没带退出码 %q: %q", tc.name, wantExit, summary)
		}
	}
}

// 会话完成通知的状态取决于进程是否还在、退出码是多少：
// 仍在运行（静默/命中提示符）算完成；自己退出则看退出码，非 0 才算失败。
func TestSessionNoteStatusFromExitCode(t *testing.T) {
	zero, two := 0, 2
	for _, tc := range []struct {
		name    string
		running bool
		exit    *int
		want    TaskStatus
	}{
		{"still running", true, nil, TaskCompleted},
		{"exited 0", false, &zero, TaskCompleted},
		{"exited 2", false, &two, TaskFailed},
		{"exit unknown", false, nil, TaskCompleted},
	} {
		if got := sessionNoteStatus(tc.running, tc.exit); got != tc.want {
			t.Errorf("%s: sessionNoteStatus = %q, 期望 %q", tc.name, got, tc.want)
		}
	}
}
