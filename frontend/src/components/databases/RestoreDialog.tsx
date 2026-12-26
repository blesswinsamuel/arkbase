import { useState } from 'react';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { toast } from 'sonner';
import {
  AlertTriangle,
  CheckCircle2,
  Loader2,
  RotateCcw,
  ShieldCheck,
  Terminal,
  XCircle,
} from 'lucide-react';
import {
  client,
  extractApiError,
  type RestoreBackupResponse,
  type StorageBackupItem,
} from '@/api/client';
import { queryKeys } from '@/api/queries';
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog';
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { ScrollArea } from '@/components/ui/scroll-area';
import { Separator } from '@/components/ui/separator';
import { formatBytes, formatDuration, formatFullDate } from '@/lib/formatters';

interface RestoreDialogProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  databaseName: string;
  backup: StorageBackupItem | null;
  onSuccess?: () => void;
}

export function RestoreDialog({
  open,
  onOpenChange,
  databaseName,
  backup,
  onSuccess,
}: RestoreDialogProps) {
  const qc = useQueryClient();
  const [confirmText, setConfirmText] = useState('');
  const [restoreResult, setRestoreResult] = useState<RestoreBackupResponse | null>(null);
  const [errorMessage, setErrorMessage] = useState<string | null>(null);

  const restoreMutation = useMutation({
    mutationFn: async () => {
      if (!backup) throw new Error('No backup selected');
      setErrorMessage(null);
      setRestoreResult(null);

      const res = await client.POST('/api/v1/databases/{id}/restore', {
        params: { path: { id: databaseName } },
        body: {
          destination: backup.destination,
          backup_path: backup.path,
        },
      });

      if (res.error) {
        throw new Error(extractApiError(res.error, 'Failed to restore database'));
      }
      return res.data;
    },
    onSuccess: (data) => {
      setRestoreResult(data);
      toast.success(`Restored ${databaseName}`);
      qc.invalidateQueries({ queryKey: queryKeys.databases });
      qc.invalidateQueries({ queryKey: queryKeys.stats });
      qc.invalidateQueries({ queryKey: ['history'] });
      onSuccess?.();
    },
    onError: (err: Error) => {
      setErrorMessage(err.message || 'Restore failed.');
      toast.error(`Restore failed for ${databaseName}`);
    },
  });

  const handleClose = () => {
    if (restoreMutation.isPending) return;
    setConfirmText('');
    setRestoreResult(null);
    setErrorMessage(null);
    onOpenChange(false);
  };

  if (!backup) return null;

  const isConfirmed = confirmText.trim() === databaseName;

  return (
    <Dialog open={open} onOpenChange={(next) => !next && handleClose()}>
      <DialogContent className="w-[calc(100%-1.5rem)] max-w-xl sm:max-w-xl max-h-[88vh] flex flex-col">
        <DialogHeader>
          <DialogTitle className="flex items-center gap-2 text-base">
            <RotateCcw className="size-4 text-destructive" />
            <span>Restore {databaseName}</span>
          </DialogTitle>
          <DialogDescription>
            This replaces existing data in <span className="font-mono font-medium text-foreground">{databaseName}</span> with the selected snapshot.
          </DialogDescription>
        </DialogHeader>

        <div className="space-y-4 overflow-y-auto py-1">
          <div className="rounded-md border bg-muted/30 p-3 text-xs space-y-2.5">
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-2.5">
              <div>
                <div className="text-muted-foreground">Destination</div>
                <div className="mt-0.5 flex items-center gap-1.5">
                  <Badge variant="secondary" className="font-mono text-[11px]">
                    {backup.destination}
                  </Badge>
                  <span className="text-muted-foreground capitalize">{backup.destination_type}</span>
                </div>
              </div>
              <div>
                <div className="text-muted-foreground">Snapshot Size</div>
                <div className="mt-0.5 font-mono font-medium tabular-nums">
                  {formatBytes(backup.size_bytes)}
                </div>
              </div>
            </div>

            <Separator />

            <div>
              <div className="text-muted-foreground">Snapshot Time</div>
              <div className="mt-0.5 text-foreground">{formatFullDate(backup.mod_time)}</div>
            </div>

            <div>
              <div className="text-muted-foreground">Source Path</div>
              <div className="mt-1 rounded border bg-background px-2 py-1.5 font-mono text-[11px] text-muted-foreground break-all">
                {backup.path}
              </div>
            </div>

            {backup.encrypted && (
              <div className="flex items-center gap-1.5 text-emerald-700 dark:text-emerald-400 text-[11px]">
                <ShieldCheck className="size-3.5 shrink-0" />
                <span>AES-256-GCM encrypted — decrypted automatically during restore</span>
              </div>
            )}
          </div>

          {restoreResult && (
            <div className="space-y-3">
              <Alert className="border-emerald-500/30 bg-emerald-500/10 text-emerald-700 dark:text-emerald-400">
                <CheckCircle2 className="size-4" />
                <AlertTitle>Restore Succeeded</AlertTitle>
                <AlertDescription className="flex flex-wrap items-center justify-between gap-2 text-emerald-700 dark:text-emerald-300">
                  <span>{restoreResult.message}</span>
                  <span className="font-mono text-[11px] tabular-nums">
                    {formatDuration(restoreResult.duration_ms)}
                  </span>
                </AlertDescription>
              </Alert>

              {restoreResult.logs && (
                <div className="space-y-1.5">
                  <div className="flex items-center gap-1.5 text-xs font-medium text-muted-foreground">
                    <Terminal className="size-3.5" />
                    <span>Output</span>
                  </div>
                  <ScrollArea className="h-44 rounded-md border border-zinc-800 bg-zinc-950 p-3">
                    <pre className="font-mono text-[11px] text-zinc-100 whitespace-pre-wrap break-words leading-relaxed">
                      {restoreResult.logs}
                    </pre>
                  </ScrollArea>
                </div>
              )}
            </div>
          )}

          {errorMessage && (
            <Alert variant="destructive">
              <XCircle className="size-4" />
              <AlertTitle>Restore Failed</AlertTitle>
              <AlertDescription className="font-mono text-[11px] whitespace-pre-wrap break-words">
                {errorMessage}
              </AlertDescription>
            </Alert>
          )}

          {!restoreResult && (
            <>
              <Alert className="border-amber-500/30 bg-amber-500/10 text-amber-800 dark:text-amber-300">
                <AlertTriangle className="size-4 text-amber-600 dark:text-amber-400" />
                <AlertTitle>Destructive action</AlertTitle>
                <AlertDescription>
                  Existing tables and rows will be dropped and overwritten. Errors stop immediately (<code className="font-mono text-[11px]">ON_ERROR_STOP=1</code>).
                </AlertDescription>
              </Alert>

              <div className="space-y-1.5">
                <label htmlFor="restore-confirm" className="text-xs text-muted-foreground">
                  Type <span className="font-mono font-semibold text-foreground">{databaseName}</span> to confirm
                </label>
                <Input
                  id="restore-confirm"
                  value={confirmText}
                  onChange={(e) => setConfirmText(e.target.value)}
                  placeholder={databaseName}
                  autoComplete="off"
                  disabled={restoreMutation.isPending}
                  className="font-mono"
                />
              </div>
            </>
          )}
        </div>

        <DialogFooter className="flex-col-reverse sm:flex-row gap-2">
          {restoreResult ? (
            <Button onClick={handleClose} className="w-full sm:w-auto">
              Close
            </Button>
          ) : (
            <>
              <Button
                variant="outline"
                onClick={handleClose}
                disabled={restoreMutation.isPending}
                className="w-full sm:w-auto"
              >
                Cancel
              </Button>
              <Button
                variant="destructive"
                onClick={() => restoreMutation.mutate()}
                disabled={!isConfirmed || restoreMutation.isPending}
                className="w-full sm:w-auto gap-1.5"
              >
                {restoreMutation.isPending ? (
                  <>
                    <Loader2 className="size-3.5 animate-spin" />
                    <span>Restoring...</span>
                  </>
                ) : (
                  <>
                    <RotateCcw className="size-3.5" />
                    <span>Restore Database</span>
                  </>
                )}
              </Button>
            </>
          )}
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
