package wrkcli

import (
	bringpkg "github.com/xhd2015/dot-pkgs/go-pkgs/gotool/bring"
	"github.com/xhd2015/wrk/wrkcli/storage"
)

// Inventory is the in-process model of registered projects, their modules, and
// soft-skipped registry paths. The dependency analysis lives in dot-pkgs so wrk
// and eluc rank and inspect the same project graph.
type Inventory = bringpkg.Inventory

// ProjectEntry is one existing registered main-repo path and its Go modules.
type ProjectEntry = bringpkg.InventoryProject

// ModuleEntry describes one go.mod under a project.
type ModuleEntry = bringpkg.InventoryModule

// RequireEntry is a single require directive from go.mod.
type RequireEntry = bringpkg.InventoryRequire

// ReplaceEntry is a single replace directive from go.mod.
type ReplaceEntry = bringpkg.InventoryReplace

// Edge is a require from a consumer module to a dependency module path whose
// owner project is known in the inventory.
type Edge = bringpkg.Edge

// ParseRequiresTolerant extracts require path@version pairs from go.mod even
// when strict modfile validation would reject some versions.
func parseRequiresTolerant(goModPath string) ([]RequireEntry, error) {
	return bringpkg.ParseRequiresTolerant(goModPath)
}

// BuildInventory loads WRK_HOME projects, soft-skips missing paths, scans
// modules, and builds ownership.
func BuildInventory(wrkHome string) (Inventory, error) {
	paths, err := storage.ListProjects(wrkHome)
	if err != nil {
		return Inventory{}, err
	}
	projects := make([]bringpkg.Project, len(paths))
	for i, path := range paths {
		projects[i] = bringpkg.Project{Path: path}
	}
	return bringpkg.BuildInventory(projects)
}
