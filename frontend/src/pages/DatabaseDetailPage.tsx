import { useState } from 'react';
import { Link, useParams, useSearchParams } from 'react-router';
import { toast } from 'sonner';
import { ArrowLeft, Clock, HardDrive, Loader2, Play, PlugZap } from 'lucide-react';
import type { DatabaseInfo, HistoryRun, StorageBackupItem } from '@/api/client';
import {
  useDatabaseBackups,
  useDatabases,
  useDatabaseTimeline,
  useTestDatabase,
  useTriggerBackup,
} from '@/api/queries';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs';
import { PageHeader } from '@/components/layout/PageHeader';
import { StatusBadge } from '@/components/shared/StatusBadge';
import { LogViewerDialog } from '@/components/shared/LogViewerDialog';
import { BackupTimeline } from '@/components/databases/BackupTimeline';
import { HistoryTab } from '@/components/databases/HistoryTab';
import { StorageBackupsTab } from '@/components/databases/StorageBackupsTab';
import { RestoreDialog } from '@/components/databases/RestoreDialog';
import { formatCron, formatDate, formatTimeUntil } from '@/lib/formatters';

export function DatabaseDetailPage() {
  const { id } = useParams<{ id: string }>();
  const [searchParams, setSearchParams] = useSearchParams();
  const activeTab = searchParams.get('tab') || 'history';

  const [selectedRun, setSelectedRun] = useState<HistoryRun | null>(null);
  const [restoreTarget, setRestoreTarget] = useState<StorageBackupItem | null>(null);

  const { data: databases = [] } = useDatabases();
  const dbInfo = databases.find((d: DatabaseInfo) => d.name === id);

  const { data: timelineRuns = [] } = useDatabaseTimeline(id);
  const { data: storageBackups = [] } = useDatabaseBackups(id);

  const triggerBackup = useTriggerBackup();
  const testDB = useTestDatabase();

  if (!id) {
    return null;
  }

  const handleBackup = async () => {
    try {
      await triggerBackup.mutateAsync(id);
      toast.success(`Backup started for ${id}`);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : 'Failed to start backup');
    }
  };

  const handleTest = async () => {
    try {
      const res = await testDB.mutateAsync(id);
      if (res?.ok) {
        toast.success(`Connected to ${id} (${res.latency_ms}ms)`);
      } else {
        toast.error(res?.message || 'Connection failed');
      }
    } catch (err) {
      toast.error(err instanceof Error ? err.message : 'Connection test failed');
    }
  };

  const targetSummary = dbInfo
    ? dbInfo.host
      ? `${dbInfo.host}:${dbInfo.port}/${dbInfo.database}`
      : dbInfo.database
    : '';

  return (
    <div className="space-y-6">
      <PageHeader
        breadcrumb={
          <div className="flex items-center gap-1.5">
            <Link to="/databases" className="inline-flex items-center gap-1 hover:text-foreground">
              <ArrowLeft className="size-3.5" />
              <span>Databases</span>
            </Link>
            <span>/</span>
            <span className="text-foreground font-medium">{id}</span>
          </div>
        }
        title={id}
        description={targetSummary || undefined}
        badge={
          <div className="flex items-center gap-1.5">
            <Badge variant="outline" className="capitalize font-mono text-[11px]">
              {dbInfo?.engine || 'postgres'}
            </Badge>
            {dbInfo?.is_running && <StatusBadge status="running" />}
          </div>
        }
        actions={
          <>
            <Button
              variant="outline"
              size="sm"
              onClick={handleTest}
              disabled={testDB.isPending}
              className="gap-1.5"
            >
              {testDB.isPending ? (
                <Loader2 className="size-3.5 animate-spin" />
              ) : (
                <PlugZap className="size-3.5" />
              )}
              <span>Test Connection</span>
            </Button>
            <Button
              size="sm"
              onClick={handleBackup}
              disabled={dbInfo?.is_running || triggerBackup.isPending}
              className="gap-1.5"
            >
              {dbInfo?.is_running ? (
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
          </>
        }
      />

      {/* Compact Metadata Strip */}
      <Card>
        <CardContent className="pt-4">
          <div className="grid grid-cols-1 gap-4 sm:grid-cols-3 text-xs">
            <div>
              <div className="text-muted-foreground">Schedule</div>
              <div className="mt-1 font-medium text-foreground">
                {formatCron(dbInfo?.schedule)}
              </div>
              {dbInfo?.schedule && (
                <div className="mt-0.5 font-mono text-[11px] text-muted-foreground">
                  {dbInfo.schedule}
                </div>
              )}
            </div>
            <div>
              <div className="text-muted-foreground">Next Scheduled Run</div>
              <div className="mt-1 font-medium text-foreground">
                {dbInfo?.next_run_at ? formatTimeUntil(dbInfo.next_run_at) : 'None'}
              </div>
              {dbInfo?.next_run_at && (
                <div className="mt-0.5 text-[11px] text-muted-foreground">
                  {formatDate(dbInfo.next_run_at)}
                </div>
              )}
            </div>
            <div>
              <div className="text-muted-foreground">Destinations</div>
              <div className="mt-1.5 flex flex-wrap gap-1">
                {dbInfo?.destinations?.length ? (
                  dbInfo.destinations.map((dst) => (
                    <Badge key={dst} variant="secondary" className="font-mono text-[10px]">
                      {dst}
                    </Badge>
                  ))
                ) : (
                  <span className="text-muted-foreground">None configured</span>
                )}
              </div>
            </div>
          </div>
        </CardContent>
      </Card>

      <BackupTimeline runs={timelineRuns} onSelectRun={setSelectedRun} />

      <Tabs
        value={activeTab}
        onValueChange={(tab) => setSearchParams({ tab }, { replace: true })}
        className="space-y-4"
      >
        <TabsList className="w-full sm:w-auto">
          <TabsTrigger value="history" className="flex-1 sm:flex-initial gap-1.5">
            <Clock className="size-3.5" />
            <span>History</span>
          </TabsTrigger>
          <TabsTrigger value="storage" className="flex-1 sm:flex-initial gap-1.5">
            <HardDrive className="size-3.5" />
            <span>Snapshots</span>
            <Badge variant="secondary" className="ml-0.5 text-[10px] tabular-nums">
              {storageBackups.length}
            </Badge>
          </TabsTrigger>
        </TabsList>

        <TabsContent value="history">
          <HistoryTab databaseName={id} onSelectRun={setSelectedRun} />
        </TabsContent>

        <TabsContent value="storage">
          <StorageBackupsTab
            databaseName={id}
            destinations={dbInfo?.destinations || []}
            onRestore={setRestoreTarget}
            onTriggerBackup={handleBackup}
            isTriggering={triggerBackup.isPending}
          />
        </TabsContent>
      </Tabs>

      <LogViewerDialog run={selectedRun} onClose={() => setSelectedRun(null)} />

      <RestoreDialog
        open={!!restoreTarget}
        onOpenChange={(open) => !open && setRestoreTarget(null)}
        databaseName={id}
        backup={restoreTarget}
      />
    </div>
  );
}
