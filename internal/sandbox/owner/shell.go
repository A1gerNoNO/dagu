// Copyright The Dagu Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package owner

import (
	"context"
	"io"
	"slices"

	"github.com/dagucloud/dagu/v2/internal/ir"
	"github.com/dagucloud/dagu/v2/internal/sandbox/guest"
)

// SandboxVariable is the variable, set to 1, that tells a program that it
// runs in a sandbox (Spec 117, "Agents").
const SandboxVariable = "IS_SANDBOX"

const (
	// shellDir is where a shell starts (Spec 117, "Commands").
	shellDir = "/root"
	// shellScript runs the login shell of root that /etc/passwd of the
	// sandbox names, as ssh does, or else /bin/sh. It starts no login
	// shell, whose profile would replace the PATH of the image.
	shellScript = `shell=/bin/sh
if [ -r /etc/passwd ]; then
	while IFS=: read -r user _ _ _ _ _ login; do
		if [ "$user" = root ]; then
			case $login in */nologin | */false) ;; *) [ -x "$login" ] && shell=$login ;; esac
			break
		fi
	done </etc/passwd
fi
exec "$shell"`
)

// ShellRequest asks for a named sandbox for a shell of a person.
type ShellRequest struct {
	Namespace Namespace
	Name      string
	// Image is the image of a sandbox that OpenShell makes, or empty for
	// the default. A sandbox of another image is refused.
	Image string
	// Log gets the lines about the sandbox: a pull, and a new sandbox.
	Log io.Writer
}

// OpenShell returns the named sandbox of req for a shell, which
// Sandbox.Shell then runs. It makes a sandbox with the defaults of Spec 117
// if there is none, and takes one that runs or is stopped with the
// settings that it has, but sandbox.deny_network of the host: a sandbox
// that runs with another deny list restarts once it is idle, as for a
// step. Like a step, the shell is refused when the memory of the sandbox
// is over sandbox.max_memory. It marks the sandbox kept before it returns,
// which Dagu then never deletes by itself.
func OpenShell(ctx context.Context, host Host, req ShellRequest) (*Sandbox, error) {
	sb := ir.DefaultSandbox()
	sb.Name, sb.Image = req.Name, req.Image
	return open(ctx, host, Request{Namespace: req.Namespace, Sandbox: sb, Log: req.Log}, true)
}

// Shell returns a command of the sandbox that runs args, or the shell of
// root without them, in /root, as "dagu sandbox shell" does. Of the host, it
// sees only shares. Its variables are those of Env, then IS_SANDBOX=1, and
// then vars, such as TERM; the last entry for a name applies. The caller sets
// the terminal, the input, and the output.
func (s *Sandbox) Shell(ctx context.Context, shares []Share, vars []string, args ...string) (*guest.Cmd, error) {
	if len(args) == 0 {
		args = []string{"/bin/sh", "-c", shellScript}
	}
	cmd, err := s.Command(ctx, Access{Shares: shares}, args[0], args[1:]...)
	if err != nil {
		return nil, err
	}
	cmd.Env = slices.Concat(s.Env(), []string{SandboxVariable + "=1"}, vars)
	cmd.Dir = shellDir
	return cmd, nil
}
