package storage

import (
	"os"
	"path/filepath"
	"testing"
)

func testHome(t *testing.T) string {
	t.Helper()
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", base)
	return base
}

func TestNormalizePathExpandsHome(t *testing.T) {
	home := testHome(t)
	project := filepath.Join(home, "Projects", "xhd2015", "wrk")
	if err := os.MkdirAll(project, 0o755); err != nil {
		t.Fatal(err)
	}
	if got, want := NormalizePath("~/Projects/xhd2015/wrk"), NormalizePath(project); got != want {
		t.Fatalf("NormalizePath(~/Projects/xhd2015/wrk) = %q, want %q", got, want)
	}
	if got, want := NormalizePath("~"), NormalizePath(home); got != want {
		t.Fatalf("NormalizePath(~) = %q, want %q", got, want)
	}
}

func TestRecordProjectStoresHomeRelativePath(t *testing.T) {
	home := testHome(t)
	wrkHome := filepath.Join(home, ".wrk")
	project := filepath.Join(home, "Projects", "xhd2015", "wrk")
	if err := os.MkdirAll(project, 0o755); err != nil {
		t.Fatal(err)
	}

	if err := RecordProject(wrkHome, project, SourceManual); err != nil {
		t.Fatal(err)
	}
	raw, err := LoadProjects(wrkHome)
	if err != nil {
		t.Fatal(err)
	}
	if len(raw.Projects) != 1 || raw.Projects[0].Path != "~/Projects/xhd2015/wrk" {
		t.Fatalf("stored projects = %#v, want one ~/Projects/xhd2015/wrk", raw.Projects)
	}

	// Re-adding through the portable form must not duplicate the project.
	if err := RecordProject(wrkHome, "~/Projects/xhd2015/wrk", SourceAuto); err != nil {
		t.Fatal(err)
	}
	raw, err = LoadProjects(wrkHome)
	if err != nil {
		t.Fatal(err)
	}
	if len(raw.Projects) != 1 {
		t.Fatalf("projects = %#v, want one entry after dedupe", raw.Projects)
	}

	want := NormalizePath(project)
	list, err := ListProjects(wrkHome)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0] != want {
		t.Fatalf("ListProjects = %#v, want [%q]", list, want)
	}
	matches, err := FindProjectsByBasename(wrkHome, "wrk")
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 1 || matches[0] != want {
		t.Fatalf("FindProjectsByBasename = %#v, want [%q]", matches, want)
	}
	removed, err := RemoveProject(wrkHome, "~/Projects/xhd2015/wrk")
	if err != nil {
		t.Fatal(err)
	}
	if !removed {
		t.Fatal("RemoveProject did not remove the project")
	}
}

func TestSaveProjectsFoldsHomeAndKeepsOutsideHomeAbsolute(t *testing.T) {
	home := testHome(t)
	wrkHome := filepath.Join(home, ".wrk")
	inside := filepath.Join(home, "Projects", "xhd2015", "wrk")
	outside := filepath.Join(t.TempDir(), "outside")
	if err := os.MkdirAll(inside, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(outside, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := SaveProjects(wrkHome, ProjectsFile{
		Version: 1,
		Projects: []Project{
			{Path: inside, Source: SourceManual},
			{Path: outside, Source: SourceManual},
		},
	}); err != nil {
		t.Fatal(err)
	}
	raw, err := LoadProjects(wrkHome)
	if err != nil {
		t.Fatal(err)
	}
	if raw.Projects[0].Path != "~/Projects/xhd2015/wrk" {
		t.Fatalf("inside path = %q, want ~/Projects/xhd2015/wrk", raw.Projects[0].Path)
	}
	if want := NormalizePath(outside); raw.Projects[1].Path != want {
		t.Fatalf("outside path = %q, want %q", raw.Projects[1].Path, want)
	}
}
