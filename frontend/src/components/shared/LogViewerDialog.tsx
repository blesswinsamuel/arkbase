import { useState } from 'react';
import { toast } from 'sonner';
import { Check, Copy, Download, Loader2, Terminal } from 'lucide-react';
import type { HistoryRun } from '@/api/client';
import { useRunLogs } from '@/api/queries';
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { ScrollArea } from '@/components/ui/scroll-area';
import { Button } from '@/components/ui/button';
import { StatusBadge } from '@/components/shared/StatusBadge';
import { formatDuration, formatFullDate } from '@/lib/formatters';

interface LogViewerDialogProps {
  run: HistoryRun | null;
  onClose: () => void;
}

export function LogViewerDialog({ run, onClose }: LogViewerDialogProps) {
  const [copied, setCopied] = useState(false);
  const { data: logs, isLoading } = useRunLogs(run?.id);

  const handleCopy = async () => {
    if (!logs) return;
    try {
      await navigator.clipboard.writeText(logs);
      setCopied(true);
      toast.success('Logs copied to clipboard');
      setTimeout(() => setCopied(false), 1500);
    } catch {
      toast.error('Could not copy logs');
    }
  };

  const handleDownload = () => {
    if (!logs || !run) return;
    const blob = new Blob([logs], { type: 'text/plain;charset=utf-8' });
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = `arkbase-${run.database_name}-${run.id.slice(0, 8)}.log`;
    document.body.appendChild(a);
    a.click();
    a.remove();
    URL.revokeObjectURL(url);
  };

  return (
    <Dialog open={!!run} onOpenChange={(open) => !open && onClose()}>
      <DialogContent className="w-[calc(100%-1.5rem)] max-w-4xl sm:max-w-4xl max-h-[88vh] flex flex-col gap-3">
        <DialogHeader className="gap-2 pr-6">
          <div className="flex flex-wrap items-center gap-2">
            <Terminal className="size-4 text-primary shrink-0" />
            <DialogTitle className="text-base font-semibold">
              {run?.database_name}
            </DialogTitle>
            {run && <StatusBadge status={run.status} />}
          </div>
          <DialogDescription className="flex flex-wrap items-center gap-x-3 gap-y-1 text-xs">
            <span className="font-mono">{run?.id}</span>
            <span>{run?.started_at ? formatFullDate(run.started_at) : ''}</span>
            <span className="font-mono tabular-nums">{formatDuration(run?.duration_ms)}</span>
          </DialogDescription>
        </DialogHeader>

        <div className="flex items-center justify-end gap-2">
          <Button
            variant="outline"
            size="sm"
            onClick={handleCopy}
            disabled={!logs || isLoading}
            className="gap-1.5"
          >
            {copied ? <Check className="size-3.5" /> : <Copy className="size-3.5" />}
            <span>{copied ? 'Copied' : 'Copy'}</span>
          </Button>
          <Button
            variant="outline"
            size="sm"
            onClick={handleDownload}
            disabled={!logs || isLoading}
            className="gap-1.5"
          >
            <Download className="size-3.5" />
            <span>Download .log</span>
          </Button>
        </div>

        <ScrollArea className="flex-1 min-h-[220px] max-h-[58vh] rounded-md border border-zinc-800 bg-zinc-950 p-4">
          {isLoading ? (
            <div className="flex items-center justify-center py-12 text-zinc-400 gap-2 text-xs">
              <Loader2 className="size-4 animate-spin" />
              <span>Loading execution logs...</span>
            </div>
          ) : (
            <pre className="font-mono text-xs text-zinc-100 whitespace-pre-wrap break-words leading-relaxed">
              {logs || 'No log output captured for this run.'}
            </pre>
          )}
        </ScrollArea>
      </DialogContent>
    </Dialog>
  );
}
