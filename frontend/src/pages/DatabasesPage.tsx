import { Link } from 'react-router';
import { toast } from 'sonner';
import {
  Activity,
  ChevronRight,
  Clock,
  Database,
  HardDrive,
  Loader2,
  Play,
  PlugZap,
} from 'lucide-react';
import type { DatabaseInfo } from '@/api/client';
import {
  useDatabases,
  useDestinations,
  useStats,
  useTestDatabase,
  useTriggerBackup,
} from '@/api/queries';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Skeleton } from '@/components/ui/skeleton';
import { PageHeader } from '@/components/layout/PageHeader';
import { StatusBadge } from '@/components/shared/StatusBadge';
import { EmptyState } from '@/components/shared/EmptyState';
import {
  formatBytes,
  formatCron,
  formatDuration,
  formatTimeAgo,
  formatTimeUntil,
} from '@/lib/formatters';

export function DatabasesPage() {
  const { data: stats } = useStats();
  const { data: databases = [], isLoading } = useDatabases();
  const { data: destinations = [] } = useDestinations();
  const triggerBackup = useTriggerBackup();
  const testDB = useTestDatabase();

  const healthyCount = databases.filter((d) => d.last_run?.status === 'success').length;
  const failedCount = databases.filter((d) => d.last_run?.status === 'failed').length;
  const runningCount = databases.filter((d) => d.is_running).length;
  const successRate = stats?.total_backups
    ? Math.round((stats.successful_count / stats.total_backups) * 100)
    : null;

  const handleBackup = async (name: string) => {
    try {
      await triggerBackup.mutateAsync(name);
      toast.success(`Backup started for ${name}`);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : `Failed to start backup for ${name}`);
    }
  };

  const handleTest = async (name: string) => {
    try {
      const res = await testDB.mutateAsync(name);
      if (res?.ok) {
        toast.success(`${name} reachable (${res.latency_ms}ms)`);
      } else {
        toast.error(`${name}: ${res?.message || 'Connection failed'}`);
      }
    } catch (err) {
      toast.error(err instanceof Error ? err.message : `Failed to test ${name}`);
    }
  };

  const targetLabel = (db: DatabaseInfo) => {
    if (db.host) return `${db.host}:${db.port}/${db.database}`;
    return db.database || 'configured via URI';
  };

  return (
    <div className="space-y-6">
      <PageHeader
        title="Databases"
        description="Declarative backup targets managed by config.yaml."
      />

      {/* Operational Summary */}
      <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
        <Card size="sm" className="gap-1.5">
          <CardHeader className="flex flex-row items-center justify-between">
            <CardTitle className="text-xs font-medium text-muted-foreground">Databases</CardTitle>
            <Database className="size-3.5 text-muted-foreground" />
          </CardHeader>
          <CardContent className="space-y-0.5">
            <div className="text-2xl font-semibold leading-tight tracking-tight tabular-nums">
              {databases.length.toLocaleString()}
            </div>
            <p className="text-xs text-muted-foreground">
              {runningCount > 0
                ? `${runningCount} backing up now`
                : failedCount > 0
                ? `${failedCount} last run failed`
                : `${healthyCount} healthy`}
            </p>
          </CardContent>
        </Card>

        <Card size="sm" className="gap-1.5">
          <CardHeader className="flex flex-row items-center justify-between">
            <CardTitle className="text-xs font-medium text-muted-foreground">Success Rate</CardTitle>
            <Activity className="size-3.5 text-muted-foreground" />
          </CardHeader>
          <CardContent className="space-y-0.5">
            <div className="text-2xl font-semibold leading-tight tracking-tight tabular-nums">
              {successRate !== null ? `${successRate}%` : '—'}
            </div>
            <p className="text-xs text-muted-foreground tabular-nums">
              {(stats?.total_backups ?? 0).toLocaleString()} recorded runs
            </p>
          </CardContent>
        </Card>

        <Card size="sm" className="gap-1.5">
          <CardHeader className="flex flex-row items-center justify-between">
            <CardTitle className="text-xs font-medium text-muted-foreground">Destinations</CardTitle>
            <HardDrive className="size-3.5 text-muted-foreground" />
          </CardHeader>
          <CardContent className="space-y-0.5">
            <div className="text-2xl font-semibold leading-tight tracking-tight tabular-nums">
              {destinations.length.toLocaleString()}
            </div>
            <p className="text-xs text-muted-foreground">
              {destinations.filter((d) => d.encrypted).length} encrypted
            </p>
          </CardContent>
        </Card>

        <Card size="sm" className="gap-1.5">
          <CardHeader className="flex flex-row items-center justify-between">
            <CardTitle className="text-xs font-medium text-muted-foreground">Last Run</CardTitle>
            <Clock className="size-3.5 text-muted-foreground" />
          </CardHeader>
          <CardContent className="space-y-0.5">
            <div className="text-2xl font-semibold leading-tight tracking-tight tabular-nums truncate">
              {stats?.last_backup_at ? formatTimeAgo(stats.last_backup_at) : 'Never'}
            </div>
            <p className="text-xs text-muted-foreground tabular-nums">
              {stats?.failed_count
                ? `${stats.failed_count.toLocaleString()} failed total`
                : 'No failures recorded'}
            </p>
          </CardContent>
        </Card>
      </div>

      {/* Databases List */}
      <Card className="py-0 gap-0">
        <CardContent className="px-0">
          {isLoading ? (
            <div className="space-y-2.5 p-4">
              {Array.from({ length: 3 }).map((_, i) => (
                <Skeleton key={i} className="h-14 w-full" />
              ))}
            </div>
          ) : databases.length === 0 ? (
            <div className="p-4">
              <EmptyState
                icon={Database}
                title="No databases configured"
                description="Add a database entry under databases: in your config.yaml and restart arkbase."
              />
            </div>
          ) : (
            <>
              {/* Desktop Table */}
              <div className="hidden md:block">
                <Table>
                  <TableHeader>
                    <TableRow className="hover:bg-transparent">
                      <TableHead className="pl-4">Database</TableHead>
                      <TableHead>Schedule</TableHead>
                      <TableHead>Destinations</TableHead>
                      <TableHead>Last Run</TableHead>
                      <TableHead className="pr-4 text-right">Actions</TableHead>
                    </TableRow>
                  </TableHeader>
                  <TableBody>
                    {databases.map((db) => (
                      <TableRow key={db.name} className="group">
                        <TableCell className="py-3 pl-4">
                          <Link
                            to={`/databases/${db.name}`}
                            className="inline-flex items-center gap-1.5 font-medium text-foreground hover:text-primary transition-colors"
                          >
                            <span>{db.name}</span>
                            <ChevronRight className="size-3.5 text-muted-foreground opacity-0 group-hover:opacity-100 transition-opacity" />
                          </Link>
                          <div className="mt-0.5 flex items-center gap-1.5 text-[11px] font-mono text-muted-foreground">
                            <span className="capitalize">{db.engine}</span>
                            <span>·</span>
                            <span className="truncate max-w-[220px]">{targetLabel(db)}</span>
                          </div>
                        </TableCell>
                        <TableCell className="py-3 text-xs">
                          <div className="font-medium text-foreground">
                            {formatCron(db.schedule)}
                          </div>
                          <div className="mt-0.5 font-mono text-[11px] text-muted-foreground">
                            {db.next_run_at ? `Next ${formatTimeUntil(db.next_run_at)}` : db.schedule || 'Manual'}
                          </div>
                        </TableCell>
                        <TableCell className="py-3">
                          <div className="flex flex-wrap gap-1">
                            {db.destinations?.map((dst) => (
                              <Badge key={dst} variant="secondary" className="font-mono text-[10px]">
                                {dst}
                              </Badge>
                            ))}
                          </div>
                        </TableCell>
                        <TableCell className="py-3">
                          {db.last_run ? (
                            <div className="space-y-1">
                              <StatusBadge status={db.is_running ? 'running' : db.last_run.status} />
                              <div className="text-[11px] text-muted-foreground tabular-nums">
                                {formatTimeAgo(db.last_run.started_at)} ·{' '}
                                <span className="font-mono">
                                  {formatBytes(db.last_run.size_bytes)} · {formatDuration(db.last_run.duration_ms)}
                                </span>
                              </div>
                            </div>
                          ) : db.is_running ? (
                            <StatusBadge status="running" />
                          ) : (
                            <span className="text-xs text-muted-foreground">Never</span>
                          )}
                        </TableCell>
                        <TableCell className="py-3 pr-4">
                          <div className="flex items-center justify-end gap-1.5">
                            <Button
                              variant="ghost"
                              size="icon"
                              className="size-8 text-muted-foreground hover:text-foreground"
                              title="Test connection"
                              aria-label={`Test connection to ${db.name}`}
                              disabled={testDB.isPending && testDB.variables === db.name}
                              onClick={() => handleTest(db.name)}
                            >
                              {testDB.isPending && testDB.variables === db.name ? (
                                <Loader2 className="size-3.5 animate-spin" />
                              ) : (
                                <PlugZap className="size-3.5" />
                              )}
                            </Button>
                            <Button
                              size="sm"
                              variant="outline"
                              disabled={db.is_running || (triggerBackup.isPending && triggerBackup.variables === db.name)}
                              onClick={() => handleBackup(db.name)}
                              className="gap-1.5"
                            >
                              {db.is_running ? (
                                <>
                                  <Loader2 className="size-3.5 animate-spin" />
                                  <span>Running</span>
                                </>
                              ) : (
                                <>
                                  <Play className="size-3.5" />
                                  <span>Backup</span>
                                </>
                              )}
                            </Button>
                          </div>
                        </TableCell>
                      </TableRow>
                    ))}
                  </TableBody>
                </Table>
              </div>

              {/* Mobile Cards */}
              <div className="space-y-3 p-3 md:hidden">
                {databases.map((db) => (
                  <div key={db.name} className="rounded-lg border bg-card p-3.5 space-y-3">
                    <div className="flex items-start justify-between gap-2">
                      <Link to={`/databases/${db.name}`} className="min-w-0 flex-1">
                        <div className="flex items-center gap-1.5 font-semibold text-sm text-foreground">
                          <span className="truncate">{db.name}</span>
                          <ChevronRight className="size-3.5 text-muted-foreground shrink-0" />
                        </div>
                        <div className="mt-0.5 truncate font-mono text-[11px] text-muted-foreground">
                          {targetLabel(db)}
                        </div>
                      </Link>
                      {db.is_running ? (
                        <StatusBadge status="running" />
                      ) : db.last_run ? (
                        <StatusBadge status={db.last_run.status} />
                      ) : (
                        <Badge variant="outline" className="text-[10px]">
                          Never
                        </Badge>
                      )}
                    </div>

                    <div className="grid grid-cols-2 gap-2 text-xs">
                      <div>
                        <div className="text-[11px] text-muted-foreground">Schedule</div>
                        <div className="font-medium">{formatCron(db.schedule)}</div>
                        {db.next_run_at && (
                          <div className="text-[11px] text-muted-foreground font-mono">
                            Next {formatTimeUntil(db.next_run_at)}
                          </div>
                        )}
                      </div>
                      <div>
                        <div className="text-[11px] text-muted-foreground">Last Run</div>
                        <div className="font-medium tabular-nums">
                          {db.last_run ? formatTimeAgo(db.last_run.started_at) : '—'}
                        </div>
                        {db.last_run && (
                          <div className="text-[11px] text-muted-foreground font-mono tabular-nums">
                            {formatBytes(db.last_run.size_bytes)} · {formatDuration(db.last_run.duration_ms)}
                          </div>
                        )}
                      </div>
                    </div>

                    {db.destinations && db.destinations.length > 0 && (
                      <div className="flex flex-wrap gap-1">
                        {db.destinations.map((dst) => (
                          <Badge key={dst} variant="secondary" className="font-mono text-[10px]">
                            {dst}
                          </Badge>
                        ))}
                      </div>
                    )}

                    <div className="flex items-center gap-2 pt-2 border-t">
                      <Button
                        size="sm"
                        className="flex-1 gap-1.5"
                        disabled={db.is_running || (triggerBackup.isPending && triggerBackup.variables === db.name)}
                        onClick={() => handleBackup(db.name)}
                      >
                        {db.is_running ? (
                          <>
                            <Loader2 className="size-3.5 animate-spin" />
                            <span>Running</span>
                          </>
                        ) : (
                          <>
                            <Play className="size-3.5" />
                            <span>Backup Now</span>
                          </>
                        )}
                      </Button>
                      <Button
                        size="sm"
                        variant="outline"
                        disabled={testDB.isPending && testDB.variables === db.name}
                        onClick={() => handleTest(db.name)}
                        className="gap-1.5"
                      >
                        {testDB.isPending && testDB.variables === db.name ? (
                          <Loader2 className="size-3.5 animate-spin" />
                        ) : (
                          <PlugZap className="size-3.5" />
                        )}
                        <span>Test</span>
                      </Button>
                    </div>
                  </div>
                ))}
              </div>
            </>
          )}
        </CardContent>
      </Card>
    </div>
  );
}
