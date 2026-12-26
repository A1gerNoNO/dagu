// Copyright The Dagu Authors
// SPDX-License-Identifier: GPL-3.0-or-later

import { SquareTerminal } from 'lucide-react';
import React from 'react';
import { Button } from '@/components/ui/button';
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { WebTerminal } from '@/features/terminal/WebTerminal';
import { useI18n } from '@/i18n/I18nProvider';
import { NAMESPACE_PARAM } from '@/lib/namespace';
import { useShellAccess } from './access';
import { SANDBOX_HOST_PARAM } from './paths';
import { ShellCommand, signInCommand } from './ShellCommand';
import { type SignInTarget, useSignIns } from './useSignIns';

/**
 * Signs the agent CLI of target in. The web terminal runs the sign-in in a
 * sandbox of its own once the dialog opens, or once the person named the
 * image of a CLI that needs one; where the terminal cannot open, the dialog
 * gives the command to run on the host, which names the namespace as that
 * host knows it. When the sign-in ends, the dialog reads the sign-ins again
 * and says whether the CLI is signed in. onClose gets whether it was. retry
 * tells that a step waits for the sign-in, which retries once the dialog
 * closes signed in.
 */
export function SignInDialog({
  target,
  retry = false,
  onClose,
}: {
  target: SignInTarget;
  retry?: boolean;
  onClose: (signedIn: boolean) => void;
}): React.ReactElement {
  const { ts } = useI18n();
  const imageId = React.useId();
  const access = useShellAccess(target.remoteNode, target.namespace);
  const [image, setImage] = React.useState('');
  // Each start counts up, which opens a new terminal; 0 opens none yet.
  const [session, setSession] = React.useState(target.needsImage ? 0 : 1);
  // Whether the CLI is signed in as read once the last terminal ended, or
  // undefined while one runs or the read did not answer.
  const [signedIn, setSignedIn] = React.useState<boolean>();
  const [ended, setEnded] = React.useState(false);
  const { data, mutate } = useSignIns(
    target.remoteNode,
    target.host,
    target.namespace
  );

  const start = () => {
    setEnded(false);
    setSignedIn(undefined);
    setSession((count) => count + 1);
  };
  const end = async () => {
    setEnded(true);
    const data = await mutate();
    setSignedIn(
      data?.signIns.find((item) => item.cli === target.cli)?.signedIn
    );
  };

  let body: React.ReactNode;
  if (access === null) {
    body = null;
  } else if (access !== 'open') {
    body = (
      <ShellCommand
        block={access}
        remoteNode={target.remoteNode}
        host={target.host ? target.hostName || target.host : undefined}
        command={signInCommand(
          target.cli,
          data?.namespaceId ?? target.namespace,
          target.needsImage ? image.trim() || 'IMAGE' : ''
        )}
      />
    );
  } else if (session === 0) {
    body = null;
  } else {
    const params: Record<string, string> = { signIn: target.cli };
    if (target.host) params[SANDBOX_HOST_PARAM] = target.host;
    if (target.namespace) params[NAMESPACE_PARAM] = target.namespace;
    if (image.trim()) params.image = image.trim();
    body = (
      <WebTerminal
        key={session}
        params={params}
        reopenLabel={ts('Sign in again')}
        onReopen={start}
        onEnd={() => void end()}
        className="h-[24rem]"
      />
    );
  }

  return (
    <Dialog open onOpenChange={(next) => !next && onClose(!!signedIn)}>
      <DialogContent className="sm:max-w-3xl">
        <DialogHeader>
          <DialogTitle>{ts('Sign in {cli}', { cli: target.cli })}</DialogTitle>
          <DialogDescription>
            {target.namespace
              ? ts(
                  'The agent steps of the namespace {namespace} that run {cli} on this host without a model connection or its API key use this sign-in.',
                  { namespace: target.namespace, cli: target.cli }
                )
              : ts(
                  'The agent steps that run {cli} on this host without a model connection or its API key use this sign-in.',
                  { cli: target.cli }
                )}{' '}
            {ts(
              'For a team, or for steps on several workers, use a model connection instead.'
            )}
          </DialogDescription>
        </DialogHeader>
        <div className="min-w-0 space-y-3 text-sm">
          {target.hostName && (
            <p>{ts('It is on the host {host}.', { host: target.hostName })}</p>
          )}
          {access === 'open' && (
            <p className="text-muted-foreground">
              {ts(
                'Dagu runs the sign-in in a sandbox of its own, which it deletes when {cli} ends. Open the link that {cli} shows in any browser.',
                { cli: target.cli }
              )}
            </p>
          )}
          {target.needsImage && (
            <form
              className="space-y-1.5"
              onSubmit={(event) => {
                event.preventDefault();
                if (access === 'open' && image.trim()) start();
              }}
            >
              <Label htmlFor={imageId}>{ts('Image')}</Label>
              <div className="flex gap-2">
                <Input
                  id={imageId}
                  value={image}
                  onChange={(e) => setImage(e.target.value)}
                  placeholder="registry.example.com/gemini"
                  autoComplete="off"
                  spellCheck={false}
                  className="font-mono"
                  disabled={access === 'open' && session > 0 && !ended}
                  autoFocus
                />
                {access === 'open' && session === 0 && (
                  <Button
                    type="submit"
                    variant="primary"
                    disabled={!image.trim()}
                  >
                    <SquareTerminal className="h-4 w-4" />
                    {ts('Start')}
                  </Button>
                )}
              </div>
              <p className="text-xs text-muted-foreground">
                {ts(
                  'Dagu knows no Linux build of {cli}, so the image of the sign-in must have it.',
                  { cli: target.cli }
                )}
              </p>
            </form>
          )}
          {body}
          {signedIn !== undefined && (
            <p role="status" className={signedIn ? '' : 'text-destructive'}>
              {signedIn
                ? retry
                  ? ts(
                      '{cli} is signed in. The step retries once this dialog closes.',
                      { cli: target.cli }
                    )
                  : ts('{cli} is signed in.', { cli: target.cli })
                : ts('{cli} has no sign-in yet.', { cli: target.cli })}
            </p>
          )}
        </div>
      </DialogContent>
    </Dialog>
  );
}
