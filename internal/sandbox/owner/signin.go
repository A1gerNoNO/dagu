// Copyright The Dagu Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package owner

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/dagucloud/dagu/v2/internal/agentcli"
	"github.com/dagucloud/dagu/v2/internal/sandbox"
)

// SignIn is whether an agent CLI that a person can sign in for the steps of
// a namespace has a sign-in on a host (Spec 117, "Agents").
type SignIn struct {
	// CLI is the name of the agent CLI.
	CLI string
	// SignedIn tells that its folder holds each file of its sign-in.
	SignedIn bool
}

// SignInDir returns the folder in which the agent CLI cli keeps the sign-in
// of a person for the namespace ns on host, and makes it when there is
// none. Only the user of Dagu can open it.
func SignInDir(host Host, ns Namespace, cli string) (string, error) {
	if _, err := signInOf(cli); err != nil {
		return "", err
	}
	dir, err := signInPath(host, ns, cli)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, dirMode); err != nil {
		return "", fmt.Errorf("make the folder of the sign-in of %s: %w", cli, err)
	}
	return dir, nil
}

// SignedIn reports whether the agent CLI cli has a sign-in for ns on host.
// It opens none of its files.
func SignedIn(host Host, ns Namespace, cli string) (bool, error) {
	in, err := signInOf(cli)
	if err != nil {
		return false, err
	}
	dir, err := signInPath(host, ns, cli)
	if err != nil {
		return false, err
	}
	signedIn, err := holds(dir, in.Files)
	if err != nil {
		return false, fmt.Errorf("read the sign-in of %s: %w", cli, err)
	}
	return signedIn, nil
}

// SignIns returns, for each agent CLI that a person can sign in, by name,
// whether it has a sign-in for ns on host.
func SignIns(host Host, ns Namespace) ([]SignIn, error) {
	var list []SignIn
	for _, cli := range agentcli.All() {
		if cli.Sandbox == nil || cli.Sandbox.SignIn == nil {
			continue
		}
		signedIn, err := SignedIn(host, ns, cli.Name)
		if err != nil {
			return nil, err
		}
		list = append(list, SignIn{CLI: cli.Name, SignedIn: signedIn})
	}
	return list, nil
}

// SignOut deletes the folder of the agent CLI cli for ns on host, with the
// sign-in in it. It returns ErrNotFound when the folder held no sign-in. A
// command of the CLI that runs meanwhile can fail.
func SignOut(ctx context.Context, host Host, ns Namespace, cli string) error {
	signedIn, err := SignedIn(host, ns, cli)
	if err != nil {
		return err
	}
	dir, err := signInPath(host, ns, cli)
	if err != nil {
		return err
	}
	if err := removeSignIns(ctx, host, dir); err != nil {
		return err
	}
	return foundIf(signedIn)
}

// DeleteSignIns deletes the folders of the agent CLIs for ns on host, with
// the sign-ins in them, as the deletion of the namespace does.
func DeleteSignIns(ctx context.Context, host Host, ns Namespace) error {
	folder, err := ns.folder()
	if err != nil {
		return err
	}
	return removeSignIns(ctx, host, filepath.Join(host.Dir, signInsDir, folder))
}

// ErrNoSignIn is the error of an agent CLI that no person signs in for
// sandboxes.
var ErrNoSignIn = errors.New("no agent CLI of that name signs in for sandboxes")

// signInOf returns the sign-in of the agent CLI cli.
func signInOf(cli string) (*agentcli.SignIn, error) {
	c, ok := agentcli.Lookup(cli)
	if !ok || c.Sandbox == nil || c.Sandbox.SignIn == nil {
		return nil, fmt.Errorf("%w: %q", ErrNoSignIn, cli)
	}
	return c.Sandbox.SignIn, nil
}

// signInPath returns the folder of the sign-in of cli, a CLI of signInOf,
// for ns on host.
func signInPath(host Host, ns Namespace, cli string) (string, error) {
	folder, err := ns.folder()
	if err != nil {
		return "", err
	}
	return filepath.Join(host.Dir, signInsDir, folder, cli), nil
}

// holds reports whether dir holds each of files, paths with slashes, as a
// regular file, with no link on its path: a program of a sandbox can make
// one.
func holds(dir string, files []string) (bool, error) {
	root, err := os.OpenRoot(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer func() { _ = root.Close() }()
	for _, name := range files {
		parts := strings.Split(name, "/")
		for i := range parts {
			info, err := root.Lstat(filepath.Join(parts[:i+1]...))
			last := i == len(parts)-1
			switch {
			case errors.Is(err, fs.ErrNotExist):
				return false, nil
			case err != nil:
				return false, err
			case !last && !info.IsDir(), last && !info.Mode().IsRegular():
				return false, nil
			}
		}
	}
	return true, nil
}

// removeSignIns removes dir, a folder in signins/ of host, when there is
// one. It moves it to trash/ first, so that a removal that stops halfway
// leaves no part of a sign-in in its place.
func removeSignIns(ctx context.Context, host Host, dir string) error {
	// Without the folder, nothing is left to remove, and disk.lock would make
	// the folder of the host.
	if _, err := os.Lstat(dir); errors.Is(err, fs.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	return withDiskLock(ctx, host.Dir, func() error {
		trash := filepath.Join(host.Dir, trashDir)
		if err := os.MkdirAll(trash, dirMode); err != nil {
			return err
		}
		gone := filepath.Join(trash, rand.Text())
		if err := os.Rename(dir, gone); errors.Is(err, fs.ErrNotExist) {
			return nil
		} else if err != nil {
			return err
		}
		if err := sandbox.RemoveAll(gone); err != nil {
			return fmt.Errorf("remove the files of the sign-in: %w", err)
		}
		return nil
	})
}
