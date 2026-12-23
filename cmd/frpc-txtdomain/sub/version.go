package sub

// Build-time version information, injected via -ldflags "-X ...".
var (
	// Version is the frpc-txtdomain release version (aligned with the frp tag).
	Version = "dev"
	// Commit is the git commit hash the binary was built from.
	Commit = "none"
	// BuildDate is the UTC build timestamp.
	BuildDate = "unknown"
)

// VersionString returns a human readable version line.
func VersionString(frpVersion string) string {
	return "frpc-txtdomain " + Version + " (frp " + frpVersion + ", commit " + Commit + ", built " + BuildDate + ")"
}
