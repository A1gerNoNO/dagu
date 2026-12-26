// Copyright The Dagu Authors
// SPDX-License-Identifier: GPL-3.0-or-later

import { render, screen } from '@testing-library/react';
import userEvent from '@/test/userEvent';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { components } from '@/api/v1/schema';
import { useQuery } from '@/hooks/api';
import type { SignInTarget } from '@/pages/sandboxes/useSignIns';
import type { DAGPageData, WorkspaceRunValue } from '../../contracts';
import {
  WorkspaceDataContext,
  type WorkspaceDataValue,
} from '../../data/context';
import { useSignInNotices } from '../useSignInNotices';

vi.mock('@/hooks/api', () => ({ useQuery: vi.fn() }));
vi.mock('@/contexts/NamespaceContext', () => ({
  useRequestNamespace: () => 'payments',
}));
const session = vi.hoisted(() => ({ canRunDags: true, canWrite: true }));
vi.mock('../../data/useWorkspacePermissions', () => ({
  useWorkspacePermissions: () => session,
}));
const editor = vi.hoisted(() => ({ openForm: vi.fn(() => true) }));
vi.mock('../../canvas/WorkspaceEditorContext', () => ({
  useWorkspaceEditor: () => ({ handle: editor, state: null }),
}));
// The dialog shows its target, and closes.
vi.mock('@/pages/sandboxes/SignInDialog', () => ({
  SignInDialog: ({
    target,
    onClose,
  }: {
    target: SignInTarget;
    onClose: (signedIn: boolean) => void;
  }) => (
    <div role="dialog">
      <span data-testid="target">{JSON.stringify(target)}</span>
      <button type="button" onClick={() => onClose(false)}>
        Close
      </button>
    </div>
  ),
}));

type DAGSignIns = components['schemas']['DAGSignIns'];

const useQueryMock = useQuery as unknown as ReturnType<typeof vi.fn>;
const mutate = vi.fn(async () => undefined);
let answer: DAGSignIns;

// The notices of the hook as a line of each notice with its buttons, and
// its dialog.
function Lines() {
  const { notices, dialog } = useSignInNotices();
  return (
    <>
      {notices.map((notice) => (
        <div key={notice.id}>
          <span>{notice.message}</span>
          <button type="button" onClick={() => notice.action?.run()}>
            {notice.action?.label}
          </button>
          {notice.secondaryAction && (
            <button type="button" onClick={notice.secondaryAction.run}>
              {notice.secondaryAction.label}
            </button>
          )}
        </div>
      ))}
      {dialog}
    </>
  );
}

function workspace(dagData: Partial<DAGPageData>): WorkspaceDataValue {
  return {
    fileName: 'review',
    dagData: { spec: 'steps: []', ...dagData } as DAGPageData,
    workspaceName: null,
    remoteNode: 'local',
    run: {} as WorkspaceRunValue,
    refresh: vi.fn(async () => undefined),
    registerHistory: () => () => {},
  };
}

function renderLines(dagData: Partial<DAGPageData>) {
  const view = render(
    <WorkspaceDataContext.Provider value={workspace(dagData)}>
      <Lines />
    </WorkspaceDataContext.Provider>
  );
  return {
    rerender: (next: Partial<DAGPageData>) =>
      view.rerender(
        <WorkspaceDataContext.Provider value={workspace(next)}>
          <Lines />
        </WorkspaceDataContext.Provider>
      ),
  };
}

// The inits of the reads of the sign-ins of the workflow.
function reads(): unknown[] {
  return useQueryMock.mock.calls
    .filter(([path]) => path === '/dags/{fileName}/sign-ins')
    .map(([, init]) => init);
}

describe('useSignInNotices', () => {
  beforeEach(() => {
    session.canRunDags = true;
    session.canWrite = true;
    answer = {
      host: 'build-1',
      missing: [
        { cli: 'claude', step: 'review' },
        { cli: 'codex', step: 'fix' },
      ],
    };
    useQueryMock.mockReset();
    useQueryMock.mockImplementation((_path: string, init: unknown) => ({
      data: init ? answer : undefined,
      mutate,
    }));
    mutate.mockClear();
    editor.openForm.mockClear();
  });

  it('names each CLI and the host once, with its buttons', async () => {
    renderLines({ sandboxSignIns: true });

    expect(reads()).toContainEqual({
      params: { path: { fileName: 'review' }, query: { remoteNode: 'local' } },
    });
    expect(
      screen.getByText(
        'claude has no model connection, API key, or sign-in on build-1.'
      )
    ).toBeVisible();
    expect(
      screen.getByText(
        'codex has no model connection, API key, or sign-in on build-1.'
      )
    ).toBeVisible();

    await userEvent.click(
      screen.getAllByRole('button', { name: 'Use a connection' })[1]!
    );
    expect(editor.openForm).toHaveBeenCalledWith('fix', 'with.connection');

    await userEvent.click(
      screen.getAllByRole('button', { name: 'Sign in' })[0]!
    );
    expect(screen.getByTestId('target')).toHaveTextContent(
      JSON.stringify({
        remoteNode: 'local',
        host: '',
        namespace: 'payments',
        cli: 'claude',
        needsImage: false,
      })
    );
  });

  // A sign-in by the command that the dialog gives is one that the dialog
  // cannot see, so each close reads the sign-ins again.
  it('reads the sign-ins again when the dialog closes', async () => {
    renderLines({ sandboxSignIns: true });
    expect(mutate).not.toHaveBeenCalled();

    await userEvent.click(
      screen.getAllByRole('button', { name: 'Sign in' })[0]!
    );
    await userEvent.click(screen.getByRole('button', { name: 'Close' }));

    expect(screen.queryByRole('dialog')).toBeNull();
    expect(mutate).toHaveBeenCalledTimes(1);
  });

  it('reads the sign-ins again when the saved workflow changes', () => {
    const view = renderLines({ sandboxSignIns: true, spec: 'a' });
    view.rerender({ sandboxSignIns: true, spec: 'a' });
    expect(mutate).not.toHaveBeenCalled();

    view.rerender({ sandboxSignIns: true, spec: 'b' });
    expect(mutate).toHaveBeenCalledTimes(1);
  });

  it('reads nothing for a workflow without such a step, or for a person who cannot run it', () => {
    renderLines({ sandboxSignIns: false });
    session.canRunDags = false;
    renderLines({ sandboxSignIns: true });

    expect(reads()).toEqual(expect.arrayContaining([null]));
    expect(reads().filter((init) => init !== null)).toEqual([]);
    expect(screen.queryByRole('button', { name: 'Sign in' })).toBeNull();
  });

  it('offers no connection to a person who cannot edit the workflow', () => {
    session.canWrite = false;
    renderLines({ sandboxSignIns: true });

    expect(screen.getAllByRole('button', { name: 'Sign in' })).toHaveLength(2);
    expect(
      screen.queryByRole('button', { name: 'Use a connection' })
    ).toBeNull();
  });
});
