package tool

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// recordingSandbox 记录被包裹的调用，并真的把命令跑起来（用 sh 代替沙箱程序），
// 这样测试覆盖的是"两条执行路径都经由沙箱"这一事实，而不是字符串拼接。
type recordingSandbox struct {
	calls int
}

func (r *recordingSandbox) Wrap(exec string, args []string) (string, []string) {
	r.calls++
	return exec, args
}

// 后台路径（Manager.Spawn / RunForeground）必须与前台一样经过沙箱，否则
// `run_in_background: true` 就是一条绕过隔离的旁路。
func TestManagerSpawnUsesSandbox(t *testing.T) {
	mgr, err := NewManager("sandbox-spawn-test")
	if err != nil {
		t.Skipf("task manager unavailable: %v", err)
	}
	defer mgr.Cleanup()
	sb := &recordingSandbox{}
	mgr.SetSandbox(sb)

	spec := SpawnSpec{Command: "echo sandboxed", Kind: KindBash, WorkingDir: os.TempDir()}
	task, finished, out, err := mgr.RunForeground(context.Background(), spec, 10*time.Second)
	if err != nil {
		t.Fatalf("RunForeground: %v", err)
	}
	if !finished {
		t.Fatalf("命令未在超时内完成")
	}
	if task != nil {
		mgr.Forget(task.ID)
	}
	if !strings.Contains(out, "sandboxed") {
		t.Fatalf("输出异常: %q", out)
	}
	if sb.calls == 0 {
		t.Fatal("后台/前台托管路径没有经过沙箱")
	}
}

// 沙箱返回的可执行文件必须被真正采用——否则沙箱只是"看起来接上了"。
func TestManagerSpawnHonorsSandboxExecutable(t *testing.T) {
	mgr, err := NewManager("sandbox-exec-test")
	if err != nil {
		t.Skipf("task manager unavailable: %v", err)
	}
	defer mgr.Cleanup()
	mgr.SetSandbox(fixedSandbox{name: filepath.Join(os.TempDir(), "definitely-not-a-real-binary")})

	spec := SpawnSpec{Command: "echo hi", Kind: KindBash, WorkingDir: os.TempDir()}
	if _, _, _, err := mgr.RunForeground(context.Background(), spec, 5*time.Second); err == nil {
		t.Fatal("沙箱可执行文件不存在时应当报错（说明确实采用了沙箱返回的可执行文件）")
	}
}

type fixedSandbox struct{ name string }

func (f fixedSandbox) Wrap(string, []string) (string, []string) { return f.name, nil }
