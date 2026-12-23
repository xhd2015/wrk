package wrkcli

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCaptureWhereExpandsHomeProjectPath(t *testing.T) {
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	wrkHome := filepath.Join(home, ".wrk")
	if err := os.MkdirAll(wrkHome, 0o755); err != nil {
		t.Fatal(err)
	}
	data := `{"version":1,"projects":[{"path":"~/Projects/xhd2015/wrk","added_at":"","source":"manual"}]}`
	if err := os.WriteFile(filepath.Join(wrkHome, "projects.json"), []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
	work := filepath.Join(home, "empty")
	if err := os.MkdirAll(work, 0o755); err != nil {
		t.Fatal(err)
	}
	res := Capture(CaptureOpts{
		Args:    []string{"--where", "wrk"},
		Dir:     work,
		WrkHome: wrkHome,
		Env:     []string{"HOME=" + home},
	})
	if res.ExitCode != 0 {
		t.Fatalf("exit %d stderr=%q", res.ExitCode, res.Stderr)
	}
	want := filepath.Join(home, "Projects", "xhd2015", "wrk") + "\n"
	if res.Stdout != want {
		t.Fatalf("stdout = %q, want %q", res.Stdout, want)
	}
}
