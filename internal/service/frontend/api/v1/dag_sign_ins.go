// Copyright The Dagu Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"slices"
	"strings"

	"github.com/dagucloud/dagu/v2/api/v1"
	"github.com/dagucloud/dagu/v2/internal/agentcli"
	"github.com/dagucloud/dagu/v2/internal/dispatch"
	"github.com/dagucloud/dagu/v2/internal/ir"
	"github.com/dagucloud/dagu/v2/internal/namespace"
	"github.com/dagucloud/dagu/v2/internal/persis"
	profilepkg "github.com/dagucloud/dagu/v2/internal/profile"
	"github.com/dagucloud/dagu/v2/internal/runtimeenv"
	"github.com/dagucloud/dagu/v2/internal/sandbox"
	"github.com/dagucloud/dagu/v2/internal/sandbox/owner"
)

// signInUse is a sandboxed step that runs an agent CLI on its sign-in, as
// far as the definition of its DAG tells.
type signInUse struct {
	cli  *agentcli.CLI
	step string
	// sandbox is the name of the sandbox of the step, or "" for a sandbox
	// of the run.
	sandbox string
}

// GetDAGSignIns names each agent CLI that a sandboxed step of a run of a DAG
// on the host of the server runs without a model connection, a key, or a
// sign-in, to a caller who can see the DAG (Spec 117, "UI and REST API").
func (a *API) GetDAGSignIns(ctx context.Context, request api.GetDAGSignInsRequestObject) (api.GetDAGSignInsResponseObject, error) {
	dag, err := a.dagRepository.GetDetails(ctx, request.FileName, persis.DAGLoadOptions{AllowBuildErrors: true})
	if errors.Is(err, os.ErrNotExist) || errors.Is(err, persis.ErrDAGNotFound) {
		return nil, &Error{HTTPStatus: http.StatusNotFound, Code: api.ErrorCodeNotFound, Message: err.Error()}
	}
	if err != nil {
		return nil, fmt.Errorf("failed to load DAG %s: %w", request.FileName, err)
	}
	if err := a.requireWorkspaceVisible(ctx, dagWorkspaceName(dag)); err != nil {
		return nil, err
	}
	host, err := os.Hostname()
	if err != nil {
		return nil, fmt.Errorf("read the name of the host of the server: %w", err)
	}
	missing, err := a.missingSignIns(ctx, request.FileName, dag)
	if err != nil {
		return nil, err
	}
	return api.GetDAGSignIns200JSONResponse{Host: host, Missing: missing}, nil
}

// missingSignIns returns the agent CLIs of signInUses that a run of dag,
// started without a choice of profile, gives no key, which have no sign-in
// for the namespace of the run on the host of the server, and whose named
// sandbox holds no sign-in that a person made in a shell there.
func (a *API) missingSignIns(ctx context.Context, fileName string, dag *ir.DAG) ([]api.MissingSignIn, error) {
	missing := []api.MissingSignIn{}
	uses := a.signInUses(dag)
	if len(uses) == 0 {
		return missing, nil
	}
	env, err := runtimeenv.Resolve(ctx, dag)
	if err != nil || !env.Complete {
		// A .env file that does not load, or whose path waits for a param,
		// can give a key that only the run knows.
		return missing, nil
	}
	keys, err := a.defaultProfileKeys(ctx, fileName, dag)
	if err != nil {
		return nil, err
	}
	names := append(variableNames(env.Env), keys...)
	uses = slices.DeleteFunc(uses, func(use signInUse) bool { return slices.ContainsFunc(names, use.cli.Model.Owns) })
	if len(uses) == 0 {
		return missing, nil
	}

	ns := owner.Namespace{Name: namespace.DefaultName}
	if scope, ok := namespaceScopeFrom(ctx); ok {
		ns = owner.NamespaceOf(scope.Namespace)
	}
	signIns, err := a.sandboxes.SignIns(ctx, ns)
	if err != nil {
		return nil, fmt.Errorf("read the sign-ins of the host: %w", err)
	}
	kept, err := a.keptSandboxes(ctx, ns, uses)
	if err != nil {
		return nil, fmt.Errorf("read the sandboxes of the host: %w", err)
	}
	for _, use := range uses {
		signedIn := slices.ContainsFunc(signIns, func(in owner.SignIn) bool { return in.CLI == use.cli.Name && in.SignedIn })
		named := slices.ContainsFunc(missing, func(m api.MissingSignIn) bool { return m.Cli == use.cli.Name })
		if !signedIn && !named && !slices.Contains(kept, use.sandbox) {
			missing = append(missing, api.MissingSignIn{Cli: use.cli.Name, Step: use.step})
		}
	}
	return missing, nil
}

// signInUses returns the sandboxed steps of dag that run an agent CLI on its
// sign-in, as far as dag tells without reading a file: those of a run that
// goes to the host of the server, in a sandbox of the default image, whose
// CLI gets no model connection and no variable that it owns from the env,
// the params, and the secrets of dag. The image of a sandbox can give
// variables of its own, and a worker reads its own .env files.
func (a *API) signInUses(dag *ir.DAG) []signInUse {
	if !a.sandboxesOn() || len(dag.BuildErrors) > 0 || dag.NodeRequired ||
		dispatch.ShouldDispatchToCoordinator(dag, a.coordinatorCli != nil, a.defaultExecMode) {
		return nil
	}
	shared := variableNames(dag.Env)
	for _, def := range dag.ParamDefs {
		shared = append(shared, def.Name)
	}
	requireConnections := a.config != nil && a.config.AI.RequireConnections
	var uses []signInUse
	for _, step := range dag.SandboxedSteps() {
		box := step.Sandbox
		if box == nil {
			box = dag.Sandbox
		}
		if box == nil || box.Image != "" && box.Image != sandbox.DefaultImage || strings.Contains(box.Name, "${") {
			continue
		}
		names := append(slices.Clone(shared), variableNames(step.Env)...)
		scope := dag.SecretScopeOf(*step)
		for _, secret := range dag.Secrets {
			if scope.Allows(secret.Name) {
				names = append(names, secret.Name)
			}
		}
		for _, cli := range agentcli.OwnSignIns(*step, dag.Harnesses, dag.LLM, requireConnections) {
			if !slices.ContainsFunc(names, cli.Model.Owns) {
				uses = append(uses, signInUse{cli: cli, step: step.Name, sandbox: box.Name})
			}
		}
	}
	return uses
}

// defaultProfileKeys returns the names of the variables that the profiles
// of a run of dag give it when the run names no profile: the global and
// workspace defaults, and the default profile of the DAG. It reads no value
// of a secret.
func (a *API) defaultProfileKeys(ctx context.Context, fileName string, dag *ir.DAG) ([]string, error) {
	if a.profileStore == nil {
		return nil, nil
	}
	// While namespaces are on, a run takes the defaults of no workspace.
	workspaceName := dagWorkspaceName(dag)
	if a.config != nil && a.config.NamespacesEnabled {
		workspaceName = ""
	}
	refs := []profilepkg.InheritedRef{profilepkg.GlobalInheritedRef()}
	if workspaceName != "" {
		ref, err := profilepkg.WorkspaceInheritedRef(workspaceName)
		if err != nil {
			return nil, err
		}
		refs = append(refs, ref)
	}
	var profiles []*profilepkg.Profile
	for _, ref := range refs {
		p, err := a.profileStore.GetInherited(ctx, ref)
		switch {
		case errors.Is(err, profilepkg.ErrNotFound):
			continue
		case err != nil:
			return nil, err
		}
		profiles = append(profiles, p)
	}
	name, err := a.defaultRunProfileName(ctx, fileName, workspaceName)
	if err != nil {
		return nil, err
	}
	if name != "" {
		p, err := a.profileStore.GetByName(ctx, name)
		if err != nil {
			return nil, a.defaultRunProfileError(err)
		}
		profiles = append(profiles, p)
	}
	var keys []string
	for _, p := range profiles {
		for _, entry := range p.Entries {
			keys = append(keys, entry.Key)
		}
	}
	return keys, nil
}

// keptSandboxes returns the names of the named sandboxes of uses in ns on
// the host of the server in which a person opened a shell. It reads the
// sandboxes of the host only when a step of uses names one.
func (a *API) keptSandboxes(ctx context.Context, ns owner.Namespace, uses []signInUse) ([]string, error) {
	if !slices.ContainsFunc(uses, func(use signInUse) bool { return use.sandbox != "" }) {
		return nil, nil
	}
	infos, err := a.sandboxes.List(ctx)
	if err != nil {
		return nil, err
	}
	var kept []string
	for _, info := range infos {
		if info.Kept && info.Namespace.ID == ns.ID {
			kept = append(kept, info.Name)
		}
	}
	return kept, nil
}

// variableNames returns the names of the KEY=VALUE entries of env.
func variableNames(env []string) []string {
	names := make([]string, 0, len(env))
	for _, entry := range env {
		name, _, _ := strings.Cut(entry, "=")
		names = append(names, name)
	}
	return names
}
