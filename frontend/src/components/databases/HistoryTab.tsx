import { useState } from 'react';
import { RefreshCw, Terminal, Clock } from 'lucide-react';
import type { HistoryRun } from '@/api/client';
import { useHistory } from '@/api/queries';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Skeleton } from '@/components/ui/skeleton';
import { StatusBadge } from '@/components/shared/StatusBadge';
import { Pagination } from '@/components/shared/Pagination';
import { EmptyState } from '@/components/shared/EmptyState';
import { formatBytes, formatDate, formatDuration, formatTimeAgo } from '@/lib/formatters';

interface HistoryTabProps {
  databaseName: string;
  onSelectRun: (run: HistoryRun) => void;
}

const PAGE_SIZE = 20;

export function HistoryTab({ databaseName, onSelectRun }: HistoryTabProps) {
  const [page, setPage] = useState(1);
  const { data, isLoading, isFetching, refetch } = useHistory({
    database: databaseName,
    page,
    limit: PAGE_SIZE,
  });

  const runs = data?.runs || [];
  const total = data?.total || 0;

  return (
    <Card className="gap-3">
      <CardHeader className="border-b">
        <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-2">
          <div>
            <CardTitle className="text-sm font-semibold">Execution History</CardTitle>
            <CardDescription className="text-xs">
              Scheduled and manual backup runs recorded for {databaseName}.
            </CardDescription>
          </div>
          <Button
            variant="outline"
            size="sm"
            onClick={() => refetch()}
            disabled={isFetching}
            className="gap-1.5 self-start sm:self-auto"
          >
            <RefreshCw className={`size-3.5 ${isFetching ? 'animate-spin' : ''}`} />
            <span>Refresh</span>
          </Button>
        </div>
      </CardHeader>

      <CardContent>
        {isLoading ? (
          <div className="space-y-2">
            {Array.from({ length: 4 }).map((_, i) => (
              <Skeleton key={i} className="h-11 w-full" />
            ))}
          </div>
        ) : runs.length === 0 ? (
          <EmptyState
            icon={Clock}
            title="No backup runs yet"
            description="Trigger a manual backup or wait for the next scheduled run."
          />
        ) : (
          <>
            {/* Desktop Table */}
            <div className="hidden md:block">
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>Status</TableHead>
                    <TableHead>Started</TableHead>
                    <TableHead>Duration</TableHead>
                    <TableHead>Size</TableHead>
                    <TableHead>Destinations</TableHead>
                    <TableHead className="text-right">Logs</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {runs.map((run) => (
                    <TableRow key={run.id}>
                      <TableCell>
                        <StatusBadge status={run.status} />
                      </TableCell>
                      <TableCell className="text-xs">
                        <div>{formatDate(run.started_at)}</div>
                        <div className="text-[11px] text-muted-foreground">
                          {formatTimeAgo(run.started_at)}
                        </div>
                      </TableCell>
                      <TableCell className="font-mono text-xs tabular-nums">
                        {formatDuration(run.duration_ms)}
                      </TableCell>
                      <TableCell className="font-mono text-xs tabular-nums">
                        {formatBytes(run.size_bytes)}
                      </TableCell>
                      <TableCell>
                        <div className="flex flex-wrap gap-1">
                          {run.destinations?.map((dst) => (
                            <Badge key={dst} variant="secondary" className="font-mono text-[10px]">
                              {dst}
                            </Badge>
                          ))}
                        </div>
                      </TableCell>
                      <TableCell className="text-right">
                        <Button
                          variant="ghost"
                          size="sm"
                          onClick={() => onSelectRun(run)}
                          className="h-8 gap-1.5"
                        >
                          <Terminal className="size-3.5 text-muted-foreground" />
                          <span>Logs</span>
                        </Button>
                      </TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            </div>

            {/* Mobile Cards */}
            <div className="space-y-2.5 md:hidden">
              {runs.map((run) => (
                <button
                  key={run.id}
                  type="button"
                  onClick={() => onSelectRun(run)}
                  className="w-full rounded-md border bg-card p-3 text-left transition-colors hover:bg-muted/40 active:bg-muted/60 space-y-2"
                >
                  <div className="flex items-center justify-between gap-2">
                    <StatusBadge status={run.status} />
                    <span className="text-[11px] text-muted-foreground">
                      {formatTimeAgo(run.started_at)}
                    </span>
                  </div>
                  <div className="flex items-center justify-between text-xs">
                    <span className="text-muted-foreground">{formatDate(run.started_at)}</span>
                    <span className="font-mono tabular-nums text-foreground">
                      {formatBytes(run.size_bytes)} · {formatDuration(run.duration_ms)}
                    </span>
                  </div>
                  {run.destinations && run.destinations.length > 0 && (
                    <div className="flex flex-wrap gap-1">
                      {run.destinations.map((dst) => (
                        <Badge key={dst} variant="secondary" className="font-mono text-[10px]">
                          {dst}
                        </Badge>
                      ))}
                    </div>
                  )}
                </button>
              ))}
            </div>

            <Pagination
              page={page}
              pageSize={PAGE_SIZE}
              total={total}
              onPageChange={setPage}
              label="runs"
            />
          </>
        )}
      </CardContent>
    </Card>
  );
}
