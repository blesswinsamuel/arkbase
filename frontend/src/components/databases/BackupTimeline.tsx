import { useState } from 'react';
import type { HistoryRun } from '@/api/client';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { Badge } from '@/components/ui/badge';
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs';
import { Tooltip, TooltipContent, TooltipProvider, TooltipTrigger } from '@/components/ui/tooltip';
import { Separator } from '@/components/ui/separator';
import { Activity, CheckCircle2, XCircle, Loader2 } from 'lucide-react';
import { formatBytes, formatDate, formatDuration, formatTimeAgo } from '@/lib/formatters';
import { cn } from '@/lib/utils';

interface BackupTimelineProps {
  runs: HistoryRun[];
  onSelectRun: (run: HistoryRun) => void;
}

export function BackupTimeline({ runs, onSelectRun }: BackupTimelineProps) {
  const [windowSize, setWindowSize] = useState<'20' | '40' | '60'>('60');

  const count = parseInt(windowSize, 10);
  const displayed = [...runs].slice(0, count).reverse();

  const total = displayed.length;
  const succeeded = displayed.filter((r) => r.status === 'success').length;
  const failed = displayed.filter((r) => r.status === 'failed').length;
  const successRate = total > 0 ? Math.round((succeeded / total) * 100) : null;
  const avgDuration =
    total > 0
      ? Math.round(displayed.reduce((sum, r) => sum + (r.duration_ms || 0), 0) / total)
      : 0;

  return (
    <Card className="gap-3">
      <CardHeader>
        <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
          <div className="flex items-center gap-2">
            <Activity className="size-4 text-primary shrink-0" />
            <CardTitle className="text-sm font-semibold">Recent Health Timeline</CardTitle>
            {successRate !== null && (
              <Badge variant="secondary" className="font-mono text-[11px] tabular-nums">
                {successRate}%
              </Badge>
            )}
          </div>

          <Tabs
            value={windowSize}
            onValueChange={(val) => {
              if (val) setWindowSize(val as '20' | '40' | '60');
            }}
          >
            <TabsList className="h-8">
              <TabsTrigger value="20" className="text-xs px-2.5">20</TabsTrigger>
              <TabsTrigger value="40" className="text-xs px-2.5">40</TabsTrigger>
              <TabsTrigger value="60" className="text-xs px-2.5">60</TabsTrigger>
            </TabsList>
          </Tabs>
        </div>
      </CardHeader>

      <CardContent className="space-y-4">
        <div className="grid grid-cols-2 sm:grid-cols-4 gap-3 text-xs">
          <div className="rounded-md border bg-muted/30 px-3 py-2">
            <div className="text-muted-foreground">Success</div>
            <div className="mt-0.5 font-semibold tabular-nums text-foreground">{succeeded}</div>
          </div>
          <div className="rounded-md border bg-muted/30 px-3 py-2">
            <div className="text-muted-foreground">Failed</div>
            <div className="mt-0.5 font-semibold tabular-nums text-foreground">{failed}</div>
          </div>
          <div className="rounded-md border bg-muted/30 px-3 py-2">
            <div className="text-muted-foreground">Avg Duration</div>
            <div className="mt-0.5 font-mono font-semibold tabular-nums text-foreground">
              {total > 0 ? formatDuration(avgDuration) : '—'}
            </div>
          </div>
          <div className="rounded-md border bg-muted/30 px-3 py-2">
            <div className="text-muted-foreground">Window</div>
            <div className="mt-0.5 font-semibold tabular-nums text-foreground">
              {total} {total === 1 ? 'run' : 'runs'}
            </div>
          </div>
        </div>

        <TooltipProvider delay={60}>
          {displayed.length === 0 ? (
            <div className="py-6 text-center text-xs text-muted-foreground rounded-md border border-dashed">
              No backup executions recorded yet.
            </div>
          ) : (
            <div className="space-y-1.5">
              <div className="flex items-center justify-between text-[11px] text-muted-foreground">
                <span>Oldest</span>
                <span>Latest</span>
              </div>
              <div className="flex flex-wrap gap-1.5 rounded-md border bg-muted/20 p-2.5">
                {displayed.map((run) => {
                  const isSuccess = run.status === 'success';
                  const isRunning = run.status === 'running';

                  return (
                    <Tooltip key={run.id}>
                      <TooltipTrigger
                        onClick={() => onSelectRun(run)}
                        aria-label={`${run.status} backup at ${formatDate(run.started_at)}`}
                        className={cn(
                          'h-6 w-3 sm:h-7 sm:w-2.5 rounded-[3px] transition-transform hover:scale-y-115 active:scale-95 cursor-pointer outline-hidden focus-visible:ring-2 focus-visible:ring-ring',
                          isRunning
                            ? 'bg-amber-500 animate-pulse'
                            : isSuccess
                            ? 'bg-emerald-500/90 hover:bg-emerald-500'
                            : 'bg-rose-500/90 hover:bg-rose-500'
                        )}
                      />
                      <TooltipContent
                        side="top"
                        sideOffset={6}
                        className="flex w-56 flex-col items-stretch gap-2 rounded-md border bg-popover p-3 text-xs text-popover-foreground shadow-md [&>span]:bg-popover [&>span]:fill-popover"
                      >
                        <div className="flex items-center justify-between gap-2 border-b pb-1.5">
                          <span className="flex items-center gap-1.5 font-medium capitalize">
                            {isSuccess ? (
                              <CheckCircle2 className="size-3.5 text-emerald-500" />
                            ) : isRunning ? (
                              <Loader2 className="size-3.5 text-amber-500 animate-spin" />
                            ) : (
                              <XCircle className="size-3.5 text-rose-500" />
                            )}
                            {run.status}
                          </span>
                          <span className="font-mono text-[11px] text-muted-foreground tabular-nums">
                            {formatTimeAgo(run.started_at)}
                          </span>
                        </div>
                        <div className="space-y-1 text-[11px]">
                          <div className="text-muted-foreground">{formatDate(run.started_at)}</div>
                          <div className="flex justify-between font-mono tabular-nums">
                            <span className="text-muted-foreground">Duration</span>
                            <span className="font-medium text-foreground">{formatDuration(run.duration_ms)}</span>
                          </div>
                          <div className="flex justify-between font-mono tabular-nums">
                            <span className="text-muted-foreground">Size</span>
                            <span className="font-medium text-foreground">{formatBytes(run.size_bytes)}</span>
                          </div>
                        </div>
                      </TooltipContent>
                    </Tooltip>
                  );
                })}
              </div>
            </div>
          )}
        </TooltipProvider>

        <Separator />

        <div className="flex flex-wrap items-center justify-between gap-2 text-[11px] text-muted-foreground">
          <div className="flex items-center gap-3">
            <span className="flex items-center gap-1.5">
              <span className="size-2 rounded-[2px] bg-emerald-500" />
              Success
            </span>
            <span className="flex items-center gap-1.5">
              <span className="size-2 rounded-[2px] bg-rose-500" />
              Failed
            </span>
            <span className="flex items-center gap-1.5">
              <span className="size-2 rounded-[2px] bg-amber-500" />
              Running
            </span>
          </div>
          <span>Tap or click a bar to inspect logs</span>
        </div>
      </CardContent>
    </Card>
  );
}
