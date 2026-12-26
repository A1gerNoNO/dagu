// Copyright The Dagu Authors
// SPDX-License-Identifier: GPL-3.0-or-later

import { KeyRound } from 'lucide-react';
import { useState } from 'react';
import { NodeStatus, SandboxLimit, type components } from '@/api/v1/schema';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { useRequestNamespace } from '@/contexts/NamespaceContext';
import { useRemoteNode } from '@/contexts/RemoteNodeContext';
import { I18nTemplate } from '@/i18n/I18nTemplate';
import { useI18n } from '@/i18n/I18nProvider';
import { isHarnessStep } from '@/lib/harness-step';
import { useShellAccess } from '@/pages/sandboxes/access';
import { CopyableBlock } from '@/pages/sandboxes/CopyableBlock';
import { HostLoadError } from '@/pages/sandboxes/HostLoadError';
import { hostID, useSandboxHosts } from '@/pages/sandboxes/hosts';
import { signInCommand } from '@/pages/sandboxes/ShellCommand';
import { SignInDialog } from '@/pages/sandboxes/SignInDialog';
import { type SignInTarget, useSignIns } from '@/pages/sandboxes/useSignIns';
import type { ApiNode } from '../contracts';

type NodeSandbox = components['schemas']['NodeSandbox'];

// The refused destinations shown before the user asks for all of them.
const REFUSED_SHOWN = 5;
// The characters of a digest shown after its algorithm.
const DIGEST_SHOWN = 12;
// The worker ID of a run on the node itself, which runs no worker.
const LOCAL_WORKER = 'local';

/**
 * The sandbox of the latest attempt of a step: its name, its image and the
 * digest of that, each limit that it reached, and the destinations that it
 * refused. A `harness.run` step that failed because its CLI had no sign-in
 * offers an admin the sign-in of that CLI. workerId is the worker of the
 * run, on whose host the sandbox is.
 */
export function StepSandbox({
  node,
  sandbox,
  workerId,
}: {
  node: ApiNode;
  sandbox: NodeSandbox;
  workerId?: string;
}) {
  const { ts } = useI18n();
  const limits = sandbox.limits ?? [];
  const refused = sandbox.refused ?? [];
  const notSignedIn = sandbox.notSignedIn ?? [];
  return (
    <section
      className="space-y-1 text-xs text-muted-foreground"
      aria-label={ts('Sandbox')}
      data-testid="ww-step-sandbox"
    >
      <div className="font-medium">{ts('Sandbox')}</div>
      <div className="break-words">
        <span className="font-mono text-foreground/80">
          {sandbox.name ?? ts('A sandbox of the run')}
        </span>
        {sandbox.image && (
          <>
            {' · '}
            <span className="font-mono" title={sandbox.digest}>
              {sandbox.image}
              {sandbox.digest && `@${shortDigest(sandbox.digest)}`}
            </span>
          </>
        )}
      </div>
      {limits.length > 0 && (
        <div className="flex flex-wrap items-center gap-1">
          {limits.map((limit) => (
            <Badge key={limit} variant="warning" size="sm">
              {limit === SandboxLimit.memory
                ? ts('Reached its memory limit')
                : ts('Reached its disk limit')}
            </Badge>
          ))}
        </div>
      )}
      {refused.length > 0 && <RefusedList refused={refused} />}
      {notSignedIn.length > 0 &&
        isHarnessStep(node.step) &&
        node.status === NodeStatus.Failed && (
          <StepSignIn clis={notSignedIn} workerId={workerId} />
        )}
    </section>
  );
}

function shortDigest(digest: string): string {
  const [algorithm, hex] = digest.split(':', 2);
  return hex && hex.length > DIGEST_SHOWN
    ? `${algorithm}:${hex.slice(0, DIGEST_SHOWN)}…`
    : digest;
}

function RefusedList({ refused }: { refused: string[] }) {
  const { ts } = useI18n();
  const [all, setAll] = useState(false);
  const shown = all ? refused : refused.slice(0, REFUSED_SHOWN);
  return (
    <div>
      <div>
        {ts('Refused destinations ({count})', { count: refused.length })}
      </div>
      <ul className="font-mono text-foreground/80">
        {shown.map((destination) => (
          <li key={destination} className="break-words">
            {destination}
          </li>
        ))}
      </ul>
      {refused.length > REFUSED_SHOWN && (
        <Button
          type="button"
          variant="link"
          size="xs"
          className="h-auto px-0"
          aria-expanded={all}
          onClick={() => setAll(!all)}
        >
          {all
            ? ts('Show less')
            : ts('Show all {count}', { count: refused.length })}
        </Button>
      )}
    </div>
  );
}

/**
 * Offers a button per agent CLI of the step that had no sign-in, which
 * signs it in for the namespace of the run on the host where the step ran:
 * that of the node, or of the worker of a run on a worker. A run of a
 * worker that is not connected, or that does not manage the sandboxes of
 * its host, as one of an older release, gets the command to run on that
 * host instead. Once the CLI is signed in, the person retries the step.
 */
function StepSignIn({ clis, workerId }: { clis: string[]; workerId?: string }) {
  const remoteNode = useRemoteNode();
  const namespace = useRequestNamespace();
  const access = useShellAccess(remoteNode, namespace);
  if (access === null) return null;
  if (workerId && workerId !== LOCAL_WORKER) {
    return (
      <WorkerSignIn
        clis={clis}
        worker={workerId}
        remoteNode={remoteNode}
        namespace={namespace}
      />
    );
  }
  return (
    <SignInButtons
      clis={clis}
      remoteNode={remoteNode}
      namespace={namespace}
      host=""
    />
  );
}

/**
 * The buttons that sign clis in on the host of the worker worker while it
 * is connected and manages the sandboxes of its host, or else the commands
 * to run there. It shows nothing while it reads the hosts.
 */
function WorkerSignIn({
  clis,
  worker,
  remoteNode,
  namespace,
}: {
  clis: string[];
  worker: string;
  remoteNode: string;
  namespace: string;
}) {
  const { hosts, loading } = useSandboxHosts(remoteNode);
  if (loading) return null;
  const host = hosts.find(
    (item) => item.connected && item.workers.includes(worker)
  );
  if (!host) {
    return (
      <WorkerSignInCommand worker={worker} clis={clis} namespace={namespace} />
    );
  }
  return (
    <SignInButtons
      clis={clis}
      remoteNode={remoteNode}
      namespace={namespace}
      host={hostID(host)}
      hostName={host.name}
    />
  );
}

/**
 * A button per CLI of clis that opens the sign-in for namespace on host,
 * once the sign-ins of the host tell which CLI needs an image.
 */
function SignInButtons({
  clis,
  remoteNode,
  namespace,
  host,
  hostName,
}: {
  clis: string[];
  remoteNode: string;
  namespace: string;
  host: string;
  hostName?: string;
}) {
  const { ts } = useI18n();
  const [target, setTarget] = useState<SignInTarget | null>(null);
  const { data, error, mutate } = useSignIns(remoteNode, host, namespace);
  if (error) {
    return (
      <HostLoadError
        error={error}
        host={hostName ?? ''}
        onRetry={() => void mutate()}
      />
    );
  }
  return (
    <div className="flex flex-wrap gap-1.5 pt-1">
      {clis.map((cli) => (
        <Button
          key={cli}
          variant="outline"
          size="xs"
          disabled={!data}
          onClick={() =>
            setTarget({
              remoteNode,
              host,
              hostName,
              namespace,
              cli,
              needsImage:
                data?.signIns.find((item) => item.cli === cli)?.needsImage ??
                false,
            })
          }
        >
          <KeyRound aria-hidden="true" />
          {ts('Sign in {cli}', { cli })}
        </Button>
      ))}
      {target && (
        <SignInDialog target={target} retry onClose={() => setTarget(null)} />
      )}
    </div>
  );
}

/**
 * The commands that sign clis in on the host of the worker worker, which
 * the server cannot reach.
 */
function WorkerSignInCommand({
  worker,
  clis,
  namespace,
}: {
  worker: string;
  clis: string[];
  namespace: string;
}) {
  const { ts } = useI18n();
  return (
    <div className="space-y-1.5 pt-1 text-sm">
      <p className="text-muted-foreground">
        <I18nTemplate
          text="The step ran on the host of the worker {worker}. On that host, run:"
          values={{ worker: <code className="text-xs">{worker}</code> }}
        />
      </p>
      <CopyableBlock
        text={clis.map((cli) => signInCommand(cli, namespace)).join('\n')}
        label={ts('Copy the command')}
      />
    </div>
  );
}
