package app

import "testing"

// FragmentContextPaths returns, for the tests of the fragments, the paths of
// the elements a fragment with the given root is validated in, for one QTI
// version, in the order they are tried.
func FragmentContextPaths(v *Validator, version, root string) []string {
	var paths []string
	for _, i := range v.fragments[version].contextsFor(v.versions[version].Schema, root) {
		paths = append(paths, fragmentContexts[i].path)
	}
	return paths
}

// ForgetFragmentContexts makes a root element one that no context allows,
// in every QTI version, until the test ends.
func ForgetFragmentContexts(t *testing.T, v *Validator, root string) {
	t.Helper()
	set := func(forget bool) {
		for _, cc := range v.fragments {
			cc.mu.Lock()
			delete(cc.byRoot, root)
			if forget {
				cc.byRoot[root] = nil
			}
			cc.mu.Unlock()
		}
	}
	set(true)
	t.Cleanup(func() { set(false) })
}
