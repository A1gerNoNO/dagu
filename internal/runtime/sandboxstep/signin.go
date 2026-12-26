// Copyright The Dagu Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package sandboxstep

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strings"

	"github.com/google/uuid"

	"github.com/dagucloud/dagu/v2/internal/agentcli"
	"github.com/dagucloud/dagu/v2/internal/ir"
	"github.com/dagucloud/dagu/v2/internal/namespace"
	"github.com/dagucloud/dagu/v2/internal/sandbox"
	"github.com/dagucloud/dagu/v2/internal/sandbox/clicache"
	"github.com/dagucloud/dagu/v2/internal/sandbox/guest"
	"github.com/dagucloud/dagu/v2/internal/sandbox/owner"
)

// signInRun names the DAG run of the sandbox of a sign-in, which is a run of
// its own, with an ID of its own.
const signInRun = "sign-in"

// SignIn returns env, the variables of a command of the agent CLI cli of
// the step, with the variable by which the CLI finds the folder of its
// sign-in for the namespace of the step on this host, and the share of that
// folder, which SignIn makes when there is none (Spec 117, "Agents"). A
// command whose env sets the key of the CLI, or that variable itself, uses
// no sign-in that Dagu keeps, and SignIn returns env and nil then, as for a
// CLI that no person signs in. The caller asks only for a command without a
// model connection.
func (s *Sandbox) SignIn(cli *agentcli.CLI, env []string) ([]string, *owner.Share, error) {
	if cli == nil || cli.Sandbox == nil || cli.Sandbox.SignIn == nil {
		return env, nil, nil
	}
	in := cli.Sandbox.SignIn
	if valueOf(env, in.KeyEnv) != "" || valueOf(env, in.Home) != "" {
		return env, nil, nil
	}
	dir, err := owner.SignInDir(s.host, s.namespace, cli.Name)
	if err != nil {
		return nil, nil, onWorker(s.run, err)
	}
	return append(slices.Clone(env), in.Home+"="+dir), &owner.Share{Path: dir}, nil
}

// NotSignedIn records that the agent CLI cli of the step, which SignIn gave
// the folder of its sign-in, said that it has no sign-in and no key. It
// returns the command by which a person signs the CLI in for the namespace
// of the step, on the host of Worker.
func (s *Sandbox) NotSignedIn(cli string) string {
	s.record.NotSignedIn(cli)
	words := []string{"dagu", "sandbox", "sign-in"}
	switch {
	case !s.host.Namespaces || s.namespace.Name == namespace.DefaultName:
	case s.namespace.Remote:
		// The registry of the host of the worker does not hold the
		// namespace, so the command there knows it by its ID alone.
		words = append(words, "--namespace", s.namespace.ID)
	default:
		words = append(words, "--namespace", s.namespace.Name)
	}
	return strings.Join(append(words, cli), " ")
}

// valueOf returns the value of the variable name in env, or "" when env
// has none. The last entry for a name applies.
func valueOf(env []string, name string) string {
	for _, v := range slices.Backward(env) {
		if value, ok := strings.CutPrefix(v, name+"="); ok {
			return value
		}
	}
	return ""
}

// SignInRequest asks for a sandbox in which a person signs an agent CLI in.
type SignInRequest struct {
	Namespace owner.Namespace
	// CLI is the name of the agent CLI.
	CLI string
	// Image is the image of the sandbox, or "" for sandbox.DefaultImage.
	// When the image lacks the CLI, Dagu adds a Linux build of it, as for a
	// step, and an image of a CLI of which Dagu knows no build must have it.
	Image string
	// Log gets the lines about the sandbox, such as a pull and a download
	// of the CLI, and how to leave a CLI that stays open once it signed in.
	Log io.Writer
}

// SignInSandbox is a sandbox of its own in which a person signs an agent
// CLI in for the steps of a namespace on this host (Spec 117, "Agents").
type SignInSandbox struct {
	box *owner.Sandbox
	// host runs the sandbox, which Close deletes as the end of the run of
	// run and attempt.
	host    owner.Host
	ns      owner.Namespace
	run     ir.DAGRunRef
	attempt string
	cli     string
	in      *agentcli.SignIn
	// program runs the CLI: its name in the image, or the path of the
	// build of build.
	program string
	build   *clicache.Held
	// shares are the folder of the sign-in and that of build.
	shares []owner.Share
	// dir is the folder of the sign-in.
	dir string
}

// OpenSignIn opens a new sandbox on host for the sign-in of req, and adds
// the CLI to it when the image lacks it. Close deletes the sandbox.
func OpenSignIn(ctx context.Context, host owner.Host, req SignInRequest) (_ *SignInSandbox, err error) {
	cli, ok := agentcli.Lookup(req.CLI)
	if !ok || cli.Sandbox == nil || cli.Sandbox.SignIn == nil {
		return nil, fmt.Errorf("%w: %q", owner.ErrNoSignIn, req.CLI)
	}
	dir, err := owner.SignInDir(host, req.Namespace, cli.Name)
	if err != nil {
		return nil, err
	}
	sb := ir.DefaultSandbox()
	sb.Image = cmp.Or(req.Image, sandbox.DefaultImage)
	login, err := loginFor(ctx, sb.Image)
	if err != nil {
		return nil, err
	}
	s := &SignInSandbox{
		host:    host,
		ns:      req.Namespace,
		run:     ir.DAGRunRef{Name: signInRun, ID: uuid.NewString()},
		attempt: "1",
		cli:     cli.Name,
		in:      cli.Sandbox.SignIn,
		program: cli.Harness.Binary,
		shares:  []owner.Share{{Path: dir}},
		dir:     dir,
	}
	s.box, err = owner.Open(ctx, host, owner.Request{
		Namespace: req.Namespace,
		Run:       s.run,
		Attempt:   s.attempt,
		Sandbox:   sb,
		Login:     login,
		Log:       req.Log,
	})
	if err != nil {
		return nil, errors.Join(err, s.endRun())
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, s.Close())
		}
	}()
	probe, err := s.box.Shell(ctx, nil, nil, s.program)
	if err != nil {
		return nil, err
	}
	paths, libc, err := lookUp(probe, s.program)
	if err != nil {
		return nil, fmt.Errorf("look for %s in the sandbox: %w", s.program, err)
	}
	if paths[0] == "" {
		if cli.Sandbox.Release == nil {
			return nil, fmt.Errorf("the image %s has no %s, and Dagu knows no Linux build of it that it could add; sign it in with an image that has it", sb.Image, s.program)
		}
		if s.build, err = fetchCLI(ctx, host, req.Namespace, s.program, cli.Sandbox.Release, libc, req.Log); err != nil {
			return nil, err
		}
		s.program = s.build.Program
		s.shares = append(s.shares, owner.Share{Path: filepath.Dir(s.build.Program), ReadOnly: true})
	}
	if s.in.Quit != "" {
		_, _ = fmt.Fprintf(req.Log, "Once %s signed in, leave it with %s.\n", cli.Name, s.in.Quit)
	}
	return s, nil
}

// Command returns the command that signs the CLI in, in /root, as a shell of
// the sandbox runs. Of the host, it sees the folder of the sign-in, and the
// build of the CLI that Dagu added. vars, such as TERM, add to its
// variables. The caller sets the terminal, the input, and the output.
func (s *SignInSandbox) Command(ctx context.Context, vars []string) (*guest.Cmd, error) {
	vars = slices.Concat(s.in.Env, []string{s.in.Home + "=" + s.dir}, vars)
	return s.box.Shell(ctx, s.shares, vars, append([]string{s.program}, s.in.Args...)...)
}

// SignedIn reports whether the CLI has a sign-in for the namespace now.
func (s *SignInSandbox) SignedIn() (bool, error) {
	return owner.SignedIn(s.host, s.ns, s.cli)
}

// Close ends the use of the sandbox, whose commands that still run are
// killed, deletes it, and releases the build of the CLI.
func (s *SignInSandbox) Close() error {
	err := errors.Join(s.box.Close(), s.endRun())
	if s.build != nil {
		err = errors.Join(err, s.build.Release())
	}
	return err
}

// endRun deletes the sandbox, as the end of a DAG run deletes its own.
func (s *SignInSandbox) endRun() error {
	ctx, cancel := context.WithTimeout(context.Background(), endRunTimeout)
	defer cancel()
	return owner.EndRun(ctx, s.host, s.ns, s.run, s.attempt)
}
