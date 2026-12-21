package cli

// VersionFrom is versionFrom, for testing which version a build reports.
var VersionFrom = versionFrom

// CompareVersions is compareVersions, for testing how versions order.
var CompareVersions = compareVersions

// SetVersion has todomux report v until the test ends, as a build with the
// ldflags override would.
func SetVersion(t interface{ Cleanup(func()) }, v string) {
	old := version
	version = v
	t.Cleanup(func() { version = old })
}
