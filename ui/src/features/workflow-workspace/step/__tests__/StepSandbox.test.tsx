// Copyright The Dagu Authors
// SPDX-License-Identifier: GPL-3.0-or-later

import { render, screen, within } from '@testing-library/react';
import userEvent from '@/test/userEvent';
import { MemoryRouter } from 'react-router-dom';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { NodeStatus, SandboxLimit, type components } from '@/api/v1/schema';
import { AppBarContext } from '@/contexts/AppBarContext';
import { RemoteNodeProvider } from '@/contexts/RemoteNodeContext';
import { useQuery } from '@/hooks/api';
import { node } from '../../data/__tests__/fixtures';
import { StepSandbox } from '../StepSandbox';

vi.mock('@/hooks/api', () => ({ useQuery: vi.fn() }));
// The terminal shows the query of its socket, and ends on a click.
vi.mock('@/features/terminal/WebTerminal', () => ({
  WebTerminal: ({
    params,
    onEnd,
  }: {
    params: Record<string, string>;
    onEnd: (ending: string) => void;
  }) => (
    <div>
      <div data-testid="terminal">{JSON.stringify(params)}</div>
      <button type="button" onClick={() => onEnd('exited')}>
        End
      </button>
    </div>
  ),
}));
const session = vi.hoisted(() => ({ admin: true }));
vi.mock('@/contexts/AuthContext', () => ({
  useIsAdmin: () => session.admin,
}));
vi.mock('@/contexts/ConfigContext', () => ({
  useConfig: () => ({
    authMode: 'builtin',
    permissions: { writeDags: true, runDags: true },
  }),
}));
vi.mock('@/contexts/NamespaceContext', () => ({
  useRequestNamespace: () => 'payments',
  useNamespaces: () => ({
    enabled: true,
    namespaces: [{ name: 'payments' }],
  }),
}));

type NodeSandbox = components['schemas']['NodeSandbox'];
type SandboxHost = components['schemas']['SandboxHost'];
type SandboxSignIn = components['schemas']['SandboxSignIn'];

const useQueryMock = useQuery as unknown as ReturnType<typeof vi.fn>;

// The sign-ins that each host lists.
const signIns = vi.hoisted(() => ({ list: [] as SandboxSignIn[] }));

// The queries of the reads of sign-ins.
function signInsQueries(): unknown[] {
  return useQueryMock.mock.calls
    .filter(([path]) => path === '/sandboxes/sign-ins')
    .map(([, init]) => init?.params.query);
}

// The ID of the namespace payments, which the sign-ins of the host of a
// worker give.
const PAYMENTS_ID = '6f1c2a5e-3b7d-4e8a-9c0f-1d2e3f4a5b6c';

// The hosts of sandboxes that the server lists: its own, and that of the
// worker gpu-1, which connected is whether it is connected. Each host lists
// the sign-ins of signIns.
function serveHosts(connected = true) {
  const hosts: SandboxHost[] = [
    {
      id: 'host-of-server',
      name: 'server',
      server: true,
      connected: true,
      workers: ['local-worker'],
    },
    {
      id: 'host-of-gpu',
      name: 'gpu-1',
      server: false,
      ready: true,
      connected,
      workers: ['gpu-1'],
    },
  ];
  useQueryMock.mockImplementation(
    (path: string, init: { params: { query: { host?: string } } } | null) => {
      if (path === '/sandboxes/hosts') {
        return { data: { hosts }, mutate: vi.fn() };
      }
      const read = () => ({
        signIns: signIns.list,
        namespaceId: init?.params.query.host ? PAYMENTS_ID : undefined,
      });
      return { data: read(), mutate: vi.fn(async () => read()) };
    }
  );
}

const harness = { executorConfig: { type: 'harness', config: {} } };

// Renders the step of a run of remoteNode on the worker workerId, while the
// app bar selects appBarNode. retry retries the step.
function renderSandbox(
  sandbox: NodeSandbox,
  status = NodeStatus.Success,
  step: Record<string, unknown> = {},
  remoteNode = 'local',
  appBarNode = remoteNode,
  workerId = 'local',
  retry?: () => void
) {
  render(
    <MemoryRouter>
      <AppBarContext.Provider
        value={{ selectedRemoteNode: appBarNode } as never}
      >
        <RemoteNodeProvider remoteNode={remoteNode}>
          <StepSandbox
            node={node('fix', status, { step })}
            sandbox={sandbox}
            workerId={workerId}
            retry={retry}
          />
        </RemoteNodeProvider>
      </AppBarContext.Provider>
    </MemoryRouter>
  );
}

describe('StepSandbox', () => {
  beforeEach(() => {
    session.admin = true;
    signIns.list = [{ cli: 'claude', signedIn: false, needsImage: false }];
    useQueryMock.mockClear();
    serveHosts();
  });

  it('shows the sandbox, its image and digest, and the limits it reached', () => {
    renderSandbox({
      name: 'dev',
      image: 'node:26',
      digest: 'sha256:0123456789abcdef0123',
      limits: [SandboxLimit.memory, SandboxLimit.disk],
    });

    const section = screen.getByRole('region', { name: 'Sandbox' });
    expect(within(section).getByText('dev')).toBeVisible();
    expect(
      within(section).getByText('node:26@sha256:0123456789ab…')
    ).toHaveAttribute('title', 'sha256:0123456789abcdef0123');
    expect(within(section).getByText('Reached its memory limit')).toBeVisible();
    expect(within(section).getByText('Reached its disk limit')).toBeVisible();
  });

  it('names a sandbox of the run when the step names none', () => {
    renderSandbox({ image: 'node:26' });

    expect(screen.getByText('A sandbox of the run')).toBeVisible();
  });

  it('shows the first refused destinations, and all of them on request', async () => {
    const refused = Array.from({ length: 7 }, (_, i) => `10.0.0.${i}:443`);
    renderSandbox({ name: 'dev', refused });

    expect(screen.getByText('Refused destinations (7)')).toBeVisible();
    expect(screen.queryByText('10.0.0.6:443')).toBeNull();
    await userEvent.click(screen.getByRole('button', { name: 'Show all 7' }));
    expect(screen.getByText('10.0.0.6:443')).toBeVisible();
  });

  // The sign-in is on the node of the run, not on the one that the app bar
  // selects. Once it ends signed in, closing the dialog retries the step.
  it('signs in each CLI that had no sign-in on the node of the run, and retries', async () => {
    const retry = vi.fn();
    renderSandbox(
      { name: 'dev', notSignedIn: ['claude', 'codex'] },
      NodeStatus.Failed,
      harness,
      'local',
      'edge-1',
      'local',
      retry
    );

    expect(
      screen.getByRole('button', { name: 'Sign in codex and retry' })
    ).toBeVisible();
    await userEvent.click(
      screen.getByRole('button', { name: 'Sign in claude and retry' })
    );
    const dialog = screen.getByRole('dialog', { name: 'Sign in claude' });
    expect(within(dialog).getByTestId('terminal')).toHaveTextContent(
      JSON.stringify({ signIn: 'claude', namespace: 'payments' })
    );
    expect(signInsQueries()).toContainEqual({
      remoteNode: 'local',
      namespace: 'payments',
    });

    signIns.list = [{ cli: 'claude', signedIn: true, needsImage: false }];
    await userEvent.click(within(dialog).getByRole('button', { name: 'End' }));
    expect(
      await within(dialog).findByText(
        'claude is signed in. The step retries once this dialog closes.'
      )
    ).toBeVisible();
    expect(retry).not.toHaveBeenCalled();
    await userEvent.keyboard('{Escape}');
    expect(screen.queryByRole('dialog')).toBeNull();
    expect(retry).toHaveBeenCalledTimes(1);
  });

  it('retries nothing when the dialog closes without a sign-in', async () => {
    const retry = vi.fn();
    renderSandbox(
      { notSignedIn: ['claude'] },
      NodeStatus.Failed,
      harness,
      'local',
      'local',
      'local',
      retry
    );

    await userEvent.click(
      screen.getByRole('button', { name: 'Sign in and retry' })
    );
    await userEvent.keyboard('{Escape}');
    await userEvent.click(
      screen.getByRole('button', { name: 'Sign in and retry' })
    );
    await userEvent.click(screen.getByRole('button', { name: 'End' }));
    expect(await screen.findByText('claude has no sign-in yet.')).toBeVisible();
    await userEvent.keyboard('{Escape}');

    expect(screen.queryByRole('dialog')).toBeNull();
    expect(retry).not.toHaveBeenCalled();
  });

  it('gives the command of the sign-in for a run of a remote node', async () => {
    renderSandbox(
      { notSignedIn: ['claude'] },
      NodeStatus.Failed,
      harness,
      'edge-1'
    );

    await userEvent.click(
      screen.getByRole('button', { name: 'Sign in claude' })
    );
    expect(screen.queryByTestId('terminal')).toBeNull();
    expect(
      screen.getByText('dagu sandbox sign-in --namespace payments claude')
    ).toBeVisible();
  });

  // The host of a worker is named by its ID, which stays when the worker
  // restarts. A worker that shares the folder of the sandboxes of the
  // server has the sign-ins of the server.
  it('signs in on the host of the worker of the run', async () => {
    renderSandbox(
      { notSignedIn: ['claude'] },
      NodeStatus.Failed,
      harness,
      'local',
      'local',
      'gpu-1'
    );

    await userEvent.click(
      screen.getByRole('button', { name: 'Sign in claude' })
    );
    expect(screen.getByTestId('terminal')).toHaveTextContent(
      JSON.stringify({
        signIn: 'claude',
        host: 'host-of-gpu',
        namespace: 'payments',
      })
    );
  });

  // A command on the host of a worker names the namespace by the ID that the
  // server gives, since the registry of that host need not hold it.
  it('names the namespace by its ID in the command of a sign-in on the host of a worker', async () => {
    renderSandbox(
      { notSignedIn: ['claude'] },
      NodeStatus.Failed,
      harness,
      'edge-1',
      'edge-1',
      'gpu-1'
    );

    await userEvent.click(
      screen.getByRole('button', { name: 'Sign in claude' })
    );
    expect(
      screen.getByText(`dagu sandbox sign-in --namespace ${PAYMENTS_ID} claude`)
    ).toBeVisible();
  });

  // The web terminal reaches no worker that is not connected, nor one that
  // does not manage the sandboxes of its host, as one of an older release.
  // The error of the step names the command for that host.
  it('points to the error of the step for a run on a worker it cannot reach', () => {
    serveHosts(false);
    renderSandbox(
      { notSignedIn: ['claude'] },
      NodeStatus.Failed,
      harness,
      'local',
      'local',
      'gpu-1'
    );

    expect(screen.queryByRole('button', { name: 'Sign in claude' })).toBeNull();
    expect(screen.getByText('gpu-1')).toBeVisible();
    expect(
      screen.getByText(/run the command that the error of the step names/)
    ).toBeVisible();
  });

  // Dagu adds no build of gemini to a sandbox, so its sign-in starts once
  // the person named an image that has it.
  it('asks for the image of a CLI that Dagu cannot add', async () => {
    signIns.list = [{ cli: 'gemini', signedIn: false, needsImage: true }];
    renderSandbox({ notSignedIn: ['gemini'] }, NodeStatus.Failed, harness);

    await userEvent.click(
      screen.getByRole('button', { name: 'Sign in gemini' })
    );
    expect(screen.queryByTestId('terminal')).toBeNull();
    await userEvent.type(screen.getByLabelText('Image'), 'example/gemini');
    await userEvent.click(screen.getByRole('button', { name: 'Start' }));
    expect(screen.getByTestId('terminal')).toHaveTextContent(
      JSON.stringify({
        signIn: 'gemini',
        namespace: 'payments',
        image: 'example/gemini',
      })
    );
  });

  it('offers no sign-in for a step that succeeded, ran no harness, had its sign-in, or to another user', () => {
    const notSignedIn = ['claude'];
    renderSandbox({ notSignedIn }, NodeStatus.Success, harness);
    renderSandbox({ notSignedIn }, NodeStatus.Failed);
    renderSandbox({ name: 'dev' }, NodeStatus.Failed, harness);
    session.admin = false;
    renderSandbox({ notSignedIn }, NodeStatus.Failed, harness);

    expect(screen.getAllByRole('region', { name: 'Sandbox' })).toHaveLength(4);
    expect(screen.queryByRole('button', { name: /Sign in/ })).toBeNull();
  });
});
