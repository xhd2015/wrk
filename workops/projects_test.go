package workops

import (
	"os"
	"path/filepath"
	"testing"
)

func TestListProjectsExpandsHome(t *testing.T) {
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	wrkHome := filepath.Join(home, ".wrk")
	if err := os.MkdirAll(wrkHome, 0o755); err != nil {
		t.Fatal(err)
	}
	data := `{"version":1,"projects":[{"path":"~/Projects/xhd2015/wrk","added_at":"","source":"manual"}]}`
	if err := os.WriteFile(filepath.Join(wrkHome, "projects.json"), []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
	projects, err := ListProjects(wrkHome)
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(home, "Projects", "xhd2015", "wrk")
	if len(projects) != 1 || projects[0].Path != want {
		t.Fatalf("ListProjects = %#v, want path %q", projects, want)
	}
}
