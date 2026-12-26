// Copyright The Dagu Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package cmd

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"text/tabwriter"

	"github.com/google/uuid"
	"github.com/spf13/cobra"

	"github.com/dagucloud/dagu/v2/internal/namespace"
	"github.com/dagucloud/dagu/v2/internal/persis/file/namespaceregistry"
	"github.com/dagucloud/dagu/v2/internal/runtime/sandboxstep"
	"github.com/dagucloud/dagu/v2/internal/sandbox/guest"
	"github.com/dagucloud/dagu/v2/internal/sandbox/owner"
)

var sandboxSignInImageFlag = commandLineFlag{
	name:  "image",
	usage: "Image of the sandbox of the sign-in; it needs the CLI when Dagu knows no Linux build of it",
}

func sandboxSignInCommand() *cobra.Command {
	return NewCommand(&cobra.Command{
		Use:   "sign-in [<cli>]",
		Short: "Sign an agent CLI in for the steps of a namespace on this host",
		Long: `Sign the agent CLI in for the agent steps of the namespace that run it in a
sandbox on this host without a model connection and without its API key. Without
a CLI, list the CLIs that a person can sign in, and whether each is signed in.

It opens a sandbox of its own, from the image of --image or the default image,
adds the CLI as for a step when the image lacks it, and runs the sign-in of the
CLI that needs no browser on this host: the CLI shows a link to open in a
browser anywhere, and then takes the code that the page shows, or waits until
the code that it shows is entered there. Dagu deletes the sandbox once the CLI
ends. It knows no Linux build of gemini, whose sign-in needs an image that has
it.

Dagu keeps the sign-in in a folder of this host that only the user of Dagu can
open, and never reads it. A command of a step sees it only while it runs the
CLI: other commands, other steps, and shells do not. Each agent that uses the
sign-in can read it. For a team, or for steps that run on several workers, use a
model connection instead.

  dagu sandbox sign-in claude
  dagu sandbox sign-in --image registry.example.com/gemini gemini`,
		Args: cobra.MaximumNArgs(1),
	}, []commandLineFlag{sandboxSignInImageFlag}, runSandboxSignIn)
}

func runSandboxSignIn(ctx *Context, args []string) error {
	image, err := ctx.StringParam(sandboxSignInImageFlag.name)
	if err != nil {
		return err
	}
	ns, err := signInNamespace(ctx)
	if err != nil {
		return err
	}
	host := sandboxstep.HostOf(ctx.Config)
	list, err := owner.SignIns(host, ns)
	if err != nil {
		return err
	}
	if len(args) == 0 {
		return writeSignIns(ctx, list)
	}
	cli := args[0]
	if err := knownSignIn(list, cli); err != nil {
		return err
	}
	scope := signInScope(ctx, ns)
	stderr := ctx.Command.ErrOrStderr()
	sb, err := sandboxstep.OpenSignIn(ctx, host, sandboxstep.SignInRequest{Namespace: ns, CLI: cli, Image: image, Log: stderr})
	if err != nil {
		return fmt.Errorf("sign %s in%s: %w", cli, scope, err)
	}
	defer func() { _ = sb.Close() }()
	err = runShell(func(vars []string) (*guest.Cmd, error) {
		return sb.Command(ctx, vars)
	}, os.Stdin, os.Stdout, os.Stderr)
	if err != nil {
		return exitStatusOf(ctx, err)
	}
	signedIn, err := sb.SignedIn()
	switch {
	case err != nil:
		return err
	case !signedIn:
		return fmt.Errorf("%s ended without a sign-in", cli)
	}
	_, err = fmt.Fprintf(ctx.Command.OutOrStdout(), "Signed %s in%s.\n", cli, scope)
	return err
}

func sandboxSignOutCommand() *cobra.Command {
	return NewCommand(&cobra.Command{
		Use:   "sign-out <cli>",
		Short: "Delete the sign-in of an agent CLI for a namespace on this host",
		Long: `Delete the sign-in of the agent CLI for the steps of the namespace on this host,
with what the CLI keeps beside it, such as its settings and its sessions. A step
that runs the CLI meanwhile can fail.`,
		Args: cobra.ExactArgs(1),
	}, nil, func(ctx *Context, args []string) error {
		ns, err := signInNamespace(ctx)
		if err != nil {
			return err
		}
		host := sandboxstep.HostOf(ctx.Config)
		list, err := owner.SignIns(host, ns)
		if err != nil {
			return err
		}
		cli := args[0]
		if err := knownSignIn(list, cli); err != nil {
			return err
		}
		scope := signInScope(ctx, ns)
		err = owner.SignOut(ctx, host, ns, cli)
		switch {
		case errors.Is(err, owner.ErrNotFound):
			return fmt.Errorf("%s has no sign-in%s", cli, scope)
		case err != nil:
			return fmt.Errorf("sign %s out%s: %w", cli, scope, err)
		}
		_, err = fmt.Fprintf(ctx.Command.OutOrStdout(), "Signed %s out%s.\n", cli, scope)
		return err
	})
}

// signInNamespace returns the namespace of the sign-ins that a command
// addresses: one that exists, as sandboxNamespace finds it, or the ID of one
// that the registry of this host does not hold, as the error of a step on a
// worker names it.
func signInNamespace(ctx *Context) (owner.Namespace, error) {
	ns, _, err := sandboxNamespace(ctx, false)
	id := namedNamespace(ctx.Command)
	if err == nil || !isNamespaceID(id) {
		return ns, err
	}
	p, err := namespaceregistry.New(ctx.Config.Paths.DataDir).GetByID(ctx, id)
	switch {
	case err == nil:
		return owner.NamespaceOf(p), nil
	case !errors.Is(err, namespace.ErrNotFound):
		return owner.Namespace{}, err
	}
	return owner.Namespace{ID: id, Name: id, Remote: true}, nil
}

// isNamespaceID reports whether id is a UUID as the registry of namespaces
// writes one.
func isNamespaceID(id string) bool {
	parsed, err := uuid.Parse(id)
	return err == nil && parsed.String() == id
}

// knownSignIn returns an error that names the CLIs of list when cli is none
// of them.
func knownSignIn(list []owner.SignIn, cli string) error {
	if slices.ContainsFunc(list, func(in owner.SignIn) bool { return in.CLI == cli }) {
		return nil
	}
	names := make([]string, len(list))
	for i, in := range list {
		names[i] = in.CLI
	}
	return fmt.Errorf("%q is no agent CLI that Dagu signs in; these are %s", cli, strings.Join(names, ", "))
}

// signInScope names ns, the namespace of a sign-in, at the end of a
// message, while namespaces are on.
func signInScope(ctx *Context, ns owner.Namespace) string {
	if ctx.Config.NamespacesEnabled {
		return " for namespace " + ns.Name
	}
	return ""
}

// writeSignIns writes list as a table.
func writeSignIns(ctx *Context, list []owner.SignIn) error {
	w := tabwriter.NewWriter(ctx.Command.OutOrStdout(), 0, 0, 2, ' ', 0)
	if _, err := fmt.Fprintln(w, "CLI\tSIGNED IN"); err != nil {
		return err
	}
	for _, in := range list {
		signedIn := "no"
		if in.SignedIn {
			signedIn = "yes"
		}
		if _, err := fmt.Fprintf(w, "%s\t%s\n", in.CLI, signedIn); err != nil {
			return err
		}
	}
	return w.Flush()
}
