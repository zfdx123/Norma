package tool

import (
	"strings"
	"testing"
)

// fakeSandbox 记录被包裹的 shell 调用，用来断言两条执行路径都走了同一个接缝。
type fakeSandbox struct {
	name string
	args []string
}

func (f *fakeSandbox) Wrap(exec string, args []string) (string, []string) {
	f.name = exec
	f.args = args
	out := []string{"--sandbox", exec}
	return "sandbox-runner", append(out, args...)
}

// 沙箱接缝必须同时覆盖前台（runBashSync）与后台（Manager.Spawn）两条路径：
// 只包前台等于给攻击者留一条 `run_in_background` 的旁路。
func TestApplySandboxWrapsShellInvocation(t *testing.T) {
	sb := &fakeSandbox{}
	name, args := applySandbox(sb, "sh", []string{"-c", "echo hi"})
	if name != "sandbox-runner" {
		t.Fatalf("exec = %q, want sandbox-runner", name)
	}
	joined := strings.Join(args, " ")
	if !strings.Contains(joined, "--sandbox sh -c echo hi") {
		t.Fatalf("args 未按沙箱包装传参: %v", args)
	}
	if sb.name != "sh" || len(sb.args) != 2 || sb.args[0] != "-c" {
		t.Fatalf("沙箱收到的原始调用不对: %q %v", sb.name, sb.args)
	}
}

// nil 沙箱必须完全保持旧行为（宿主未启用沙箱时零影响）。
func TestApplySandboxNilKeepsLegacyInvocation(t *testing.T) {
	name, args := applySandbox(nil, "sh", []string{"-c", "echo hi"})
	if name != "sh" || len(args) != 2 || args[0] != "-c" || args[1] != "echo hi" {
		t.Fatalf("nil 沙箱改变了调用: %q %v", name, args)
	}
}
