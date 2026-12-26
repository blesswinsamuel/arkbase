import { useState } from 'react';
import { Link } from 'react-router';
import { Clock, RefreshCw, Terminal } from 'lucide-react';
import type { HistoryRun } from '@/api/client';
import { useDatabases, useHistory } from '@/api/queries';
import { Card, CardContent } from '@/components/ui/card';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Skeleton } from '@/components/ui/skeleton';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { PageHeader } from '@/components/layout/PageHeader';
import { StatusBadge } from '@/components/shared/StatusBadge';
import { LogViewerDialog } from '@/components/shared/LogViewerDialog';
import { Pagination } from '@/components/shared/Pagination';
import { EmptyState } from '@/components/shared/EmptyState';
import { formatBytes, formatDate, formatDuration, formatTimeAgo } from '@/lib/formatters';

const PAGE_SIZE = 20;

export function HistoryPage() {
  const [selectedRun, setSelectedRun] = useState<HistoryRun | null>(null);
  const [dbFilter, setDbFilter] = useState('all');
  const [statusFilter, setStatusFilter] = useState('all');
  const [page, setPage] = useState(1);

  const { data: databases = [] } = useDatabases();
  const { data, isLoading, isFetching, refetch } = useHistory({
    database: dbFilter === 'all' ? undefined : dbFilter,
    status: statusFilter === 'all' ? undefined : statusFilter,
    page,
    limit: PAGE_SIZE,
  });

  const runs = data?.runs || [];
  const total = data?.total || 0;

  return (
    <div className="space-y-6">
      <PageHeader
        title="Backup History"
        description="Global execution log across all configured databases."
        actions={
          <Button
            variant="outline"
            size="sm"
            onClick={() => refetch()}
            disabled={isFetching}
            className="gap-1.5"
          >
            <RefreshCw className={`size-3.5 ${isFetching ? 'animate-spin' : ''}`} />
            <span>Refresh</span>
          </Button>
        }
      />

      {/* Filter Bar */}
      <div className="flex flex-wrap items-center gap-2">
        <Select
          value={dbFilter}
          onValueChange={(val) => {
            if (val) {
              setDbFilter(val);
              setPage(1);
            }
          }}
        >
          <SelectTrigger className="w-[170px] h-8 text-xs">
            <SelectValue placeholder="All databases" />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="all">All databases</SelectItem>
            {databases.map((db) => (
              <SelectItem key={db.name} value={db.name}>
                {db.name}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>

        <Select
          value={statusFilter}
          onValueChange={(val) => {
            if (val) {
              setStatusFilter(val);
              setPage(1);
            }
          }}
        >
          <SelectTrigger className="w-[140px] h-8 text-xs">
            <SelectValue placeholder="All statuses" />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="all">All statuses</SelectItem>
            <SelectItem value="success">Success</SelectItem>
            <SelectItem value="failed">Failed</SelectItem>
            <SelectItem value="running">Running</SelectItem>
          </SelectContent>
        </Select>

        {(dbFilter !== 'all' || statusFilter !== 'all') && (
          <Button
            variant="ghost"
            size="sm"
            className="h-8 text-xs"
            onClick={() => {
              setDbFilter('all');
              setStatusFilter('all');
              setPage(1);
            }}
          >
            Reset
          </Button>
        )}
      </div>

      <Card className="py-0 gap-0">
        <CardContent className="px-0">
          {isLoading ? (
            <div className="space-y-2.5 p-4">
              {Array.from({ length: 5 }).map((_, i) => (
                <Skeleton key={i} className="h-11 w-full" />
              ))}
            </div>
          ) : runs.length === 0 ? (
            <div className="p-4">
              <EmptyState
                icon={Clock}
                title="No matching backup runs"
                description="Try clearing your filters or run a backup to see execution history."
              />
            </div>
          ) : (
            <>
              {/* Desktop Table */}
              <div className="hidden md:block">
                <Table>
                  <TableHeader>
                    <TableRow className="hover:bg-transparent">
                      <TableHead className="pl-4">Status</TableHead>
                      <TableHead>Database</TableHead>
                      <TableHead>Started</TableHead>
                      <TableHead>Duration</TableHead>
                      <TableHead>Size</TableHead>
                      <TableHead>Destinations</TableHead>
                      <TableHead className="pr-4 text-right">Logs</TableHead>
                    </TableRow>
                  </TableHeader>
                  <TableBody>
                    {runs.map((run) => (
                      <TableRow key={run.id}>
                        <TableCell className="py-2.5 pl-4">
                          <StatusBadge status={run.status} />
                        </TableCell>
                        <TableCell className="py-2.5">
                          <Link
                            to={`/databases/${run.database_name}`}
                            className="font-medium text-foreground hover:text-primary hover:underline"
                          >
                            {run.database_name}
                          </Link>
                        </TableCell>
                        <TableCell className="py-2.5 text-xs">
                          <div>{formatDate(run.started_at)}</div>
                          <div className="text-[11px] text-muted-foreground">
                            {formatTimeAgo(run.started_at)}
                          </div>
                        </TableCell>
                        <TableCell className="py-2.5 font-mono text-xs tabular-nums">
                          {formatDuration(run.duration_ms)}
                        </TableCell>
                        <TableCell className="py-2.5 font-mono text-xs tabular-nums">
                          {formatBytes(run.size_bytes)}
                        </TableCell>
                        <TableCell className="py-2.5">
                          <div className="flex flex-wrap gap-1">
                            {run.destinations?.map((dst) => (
                              <Badge key={dst} variant="secondary" className="font-mono text-[10px]">
                                {dst}
                              </Badge>
                            ))}
                          </div>
                        </TableCell>
                        <TableCell className="py-2.5 pr-4 text-right">
                          <Button
                            variant="ghost"
                            size="sm"
                            onClick={() => setSelectedRun(run)}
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
              <div className="space-y-2.5 p-3 md:hidden">
                {runs.map((run) => (
                  <button
                    key={run.id}
                    type="button"
                    onClick={() => setSelectedRun(run)}
                    className="w-full rounded-md border bg-card p-3 text-left space-y-2 transition-colors hover:bg-muted/40 active:bg-muted/60"
                  >
                    <div className="flex items-center justify-between gap-2">
                      <span className="font-medium text-sm text-foreground truncate">
                        {run.database_name}
                      </span>
                      <StatusBadge status={run.status} />
                    </div>
                    <div className="flex items-center justify-between text-xs text-muted-foreground">
                      <span>{formatDate(run.started_at)}</span>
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

              <div className="px-4 pb-4">
                <Pagination
                  page={page}
                  pageSize={PAGE_SIZE}
                  total={total}
                  onPageChange={setPage}
                  label="runs"
                />
              </div>
            </>
          )}
        </CardContent>
      </Card>

      <LogViewerDialog run={selectedRun} onClose={() => setSelectedRun(null)} />
    </div>
  );
}
