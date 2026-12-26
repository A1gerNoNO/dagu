// Copyright The Dagu Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package agentcli

import (
	"maps"
	"slices"

	"github.com/dagucloud/dagu/v2/internal/ir"
)

// Sandbox is how harness.run runs a CLI in a sandbox (Spec 117, "Agents").
type Sandbox struct {
	// Unattended are options of each attempt in a sandbox, below those of
	// the step, with which the CLI works without asking: the sandbox is the
	// protection. An attempt that sets an option of Permission, also in
	// args, gets none of them.
	Unattended map[string]any
	// Permission names the options of the CLI that decide what it may do
	// without asking, as Refusal names options.
	Permission Refusal
	// Release is the vendor's Linux build that Dagu adds to a sandbox that
	// lacks the CLI, or nil when Dagu adds none.
	Release *Release
	// SignIn is how a person signs the CLI in for the steps of a namespace,
	// or nil for a CLI that Dagu signs in for none.
	SignIn *SignIn
}

// SignIn is how the sign-in of a person reaches the steps of a CLI in their
// sandboxes. The CLI keeps it in a folder that Dagu keeps on the host for
// each namespace, and that a command of the CLI sees only while it signs in
// or runs for a step (Spec 117, "Agents").
type SignIn struct {
	// Home is the variable that names the folder of the CLI, in which it
	// keeps its sign-in, its settings, and its sessions. Each of them
	// replaces its file there by a rename, so a command sees the whole
	// folder.
	Home string
	// Files are the paths in that folder, with slashes, of the files that
	// the CLI writes once a person signed in. The folder holds a sign-in
	// while it has all of them.
	Files []string
	// Args run the sign-in without a browser on the host: the CLI shows a
	// link, and then takes a code or waits until the person entered one.
	Args []string
	// Env are the variables of the sign-in besides Home.
	Env []string
	// Quit is what a person types to leave the CLI once it signed in, for
	// a CLI that does not end by itself then, or "".
	Quit string
	// NotSignedIn is what the CLI prints when it has no sign-in and no key.
	NotSignedIn string
	// KeyEnv is the variable in which the CLI finds its API key. A command
	// with it, or with Home, uses no sign-in that Dagu keeps.
	KeyEnv string
}

// UnattendedOptions returns options, the options of an attempt of a CLI in
// a sandbox, with the unattended options of s below them, unless options
// set an option of Permission. It returns options themselves when s adds
// nothing.
func (s *Sandbox) UnattendedOptions(options map[string]any) map[string]any {
	if s == nil || len(s.Unattended) == 0 || s.Permission.In(options) {
		return options
	}
	merged := ir.NormalizeBuiltinHarnessFlagKeys(s.Unattended)
	maps.Copy(merged, options)
	return merged
}

// Libc is the C library of a Linux system, which a build of a CLI that is
// not static links to.
type Libc string

const (
	// LibcNone is no C library: a static build runs on every system.
	LibcNone Libc = ""
	// LibcGNU is the GNU C library, of Debian and Ubuntu.
	LibcGNU Libc = "glibc"
	// LibcMusl is musl, of Alpine.
	LibcMusl Libc = "musl"
)

// Release is the Linux builds that a vendor publishes of a CLI, at the
// version that its definition is written for.
type Release struct {
	Version string
	Builds  []Build
}

// Build is a vendor's build of a CLI for Linux.
type Build struct {
	// Arch is the CPU architecture as Go names it, amd64 or arm64.
	Arch string
	// Libc is the C library that the build needs.
	Libc Libc
	// URL is the HTTPS address of the file of the build.
	URL string
	// SHA256 is the digest of the file at URL, in hex.
	SHA256 string
	// Program is the path of the program in the file at URL, a gzipped tar
	// archive, or "" when the file is the program.
	Program string
}

// Build returns the build of r for a sandbox on arch with libc: one that
// links to libc, or else a static one.
func (r *Release) Build(arch string, libc Libc) (Build, bool) {
	for _, want := range slices.Compact([]Libc{libc, LibcNone}) {
		i := slices.IndexFunc(r.Builds, func(b Build) bool { return b.Arch == arch && b.Libc == want })
		if i >= 0 {
			return r.Builds[i], true
		}
	}
	return Build{}, false
}
