import { useState } from 'react';
import { toast } from 'sonner';
import {
  Download,
  Filter,
  HardDrive,
  RefreshCw,
  RotateCcw,
  ShieldCheck,
  Trash2,
} from 'lucide-react';
import { getBackupDownloadUrl, type StorageBackupItem } from '@/api/client';
import { useDatabaseBackups, useDeleteBackup } from '@/api/queries';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Skeleton } from '@/components/ui/skeleton';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from '@/components/ui/alert-dialog';
import { EmptyState } from '@/components/shared/EmptyState';
import { formatBytes, formatDate, formatTimeAgo } from '@/lib/formatters';

interface StorageBackupsTabProps {
  databaseName: string;
  destinations: string[];
  onRestore: (backup: StorageBackupItem) => void;
  onTriggerBackup: () => void;
  isTriggering: boolean;
}

export function StorageBackupsTab({
  databaseName,
  destinations,
  onRestore,
  onTriggerBackup,
  isTriggering,
}: StorageBackupsTabProps) {
  const [destinationFilter, setDestinationFilter] = useState('all');
  const [pendingDelete, setPendingDelete] = useState<StorageBackupItem | null>(null);

  const { data: backups = [], isLoading, isFetching, refetch } = useDatabaseBackups(databaseName);
  const deleteMutation = useDeleteBackup(databaseName);

  const filtered =
    destinationFilter === 'all'
      ? backups
      : backups.filter((b) => b.destination === destinationFilter);

  const handleConfirmDelete = async () => {
    if (!pendingDelete) return;
    try {
      await deleteMutation.mutateAsync({
        destination: pendingDelete.destination,
        path: pendingDelete.path,
      });
      toast.success(`Deleted ${pendingDelete.filename}`);
      setPendingDelete(null);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : 'Failed to delete backup');
    }
  };

  return (
    <>
      <Card className="gap-3">
        <CardHeader className="border-b">
          <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
            <div>
              <CardTitle className="text-sm font-semibold">Stored Snapshots</CardTitle>
              <CardDescription className="text-xs">
                Physical backup files available across configured destinations for {databaseName}.
              </CardDescription>
            </div>

            <div className="flex flex-wrap items-center gap-2">
              {destinations.length > 1 && (
                <div className="flex items-center gap-1.5">
                  <Filter className="size-3.5 text-muted-foreground" />
                  <Select
                    value={destinationFilter}
                    onValueChange={(val) => val && setDestinationFilter(val)}
                  >
                    <SelectTrigger className="w-[155px] h-8 text-xs">
                      <SelectValue placeholder="All destinations" />
                    </SelectTrigger>
                    <SelectContent>
                      <SelectItem value="all">All destinations</SelectItem>
                      {destinations.map((d) => (
                        <SelectItem key={d} value={d}>
                          {d}
                        </SelectItem>
                      ))}
                    </SelectContent>
                  </Select>
                </div>
              )}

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
            </div>
          </div>
        </CardHeader>

        <CardContent>
          {isLoading ? (
            <div className="space-y-2">
              {Array.from({ length: 4 }).map((_, i) => (
                <Skeleton key={i} className="h-12 w-full" />
              ))}
            </div>
          ) : filtered.length === 0 ? (
            <EmptyState
              icon={HardDrive}
              title="No snapshots found"
              description="No backup files match the current destination filter."
              action={
                <Button size="sm" onClick={onTriggerBackup} disabled={isTriggering}>
                  Create Backup
                </Button>
              }
            />
          ) : (
            <>
              {/* Desktop Table */}
              <div className="hidden md:block">
                <Table>
                  <TableHeader>
                    <TableRow>
                      <TableHead>Destination</TableHead>
                      <TableHead>Filename</TableHead>
                      <TableHead>Size</TableHead>
                      <TableHead>Created</TableHead>
                      <TableHead>Security</TableHead>
                      <TableHead className="text-right">Actions</TableHead>
                    </TableRow>
                  </TableHeader>
                  <TableBody>
                    {filtered.map((backup) => (
                      <TableRow key={`${backup.destination}-${backup.path}`}>
                        <TableCell>
                          <Badge variant="secondary" className="font-mono text-[11px]">
                            {backup.destination}
                          </Badge>
                          <div className="mt-0.5 text-[10px] capitalize text-muted-foreground">
                            {backup.destination_type}
                          </div>
                        </TableCell>
                        <TableCell className="max-w-xs">
                          <div className="truncate font-mono text-xs font-medium text-foreground">
                            {backup.filename}
                          </div>
                          <div className="truncate font-mono text-[11px] text-muted-foreground">
                            {backup.path}
                          </div>
                        </TableCell>
                        <TableCell className="font-mono text-xs tabular-nums">
                          {formatBytes(backup.size_bytes)}
                        </TableCell>
                        <TableCell className="text-xs">
                          <div>{formatDate(backup.mod_time)}</div>
                          <div className="text-[11px] text-muted-foreground">
                            {formatTimeAgo(backup.mod_time)}
                          </div>
                        </TableCell>
                        <TableCell>
                          {backup.encrypted ? (
                            <Badge
                              variant="outline"
                              className="gap-1 border-emerald-500/30 bg-emerald-500/10 text-emerald-700 dark:text-emerald-400 text-[10px]"
                            >
                              <ShieldCheck className="size-3" />
                              AES-256
                            </Badge>
                          ) : (
                            <span className="text-xs text-muted-foreground">Plain</span>
                          )}
                        </TableCell>
                        <TableCell>
                          <div className="flex items-center justify-end gap-1">
                            <Button
                              variant="ghost"
                              size="icon"
                              className="size-8"
                              title="Download backup"
                              aria-label={`Download ${backup.filename}`}
                              render={
                                <a
                                  href={getBackupDownloadUrl(
                                    databaseName,
                                    backup.destination,
                                    backup.path
                                  )}
                                  download={backup.filename}
                                />
                              }
                            >
                              <Download className="size-3.5" />
                            </Button>
                            <Button
                              variant="ghost"
                              size="sm"
                              onClick={() => onRestore(backup)}
                              className="h-8 gap-1.5"
                            >
                              <RotateCcw className="size-3.5" />
                              <span>Restore</span>
                            </Button>
                            <Button
                              variant="ghost"
                              size="icon"
                              className="size-8 text-muted-foreground hover:text-destructive"
                              title="Delete backup"
                              aria-label={`Delete ${backup.filename}`}
                              onClick={() => setPendingDelete(backup)}
                            >
                              <Trash2 className="size-3.5" />
                            </Button>
                          </div>
                        </TableCell>
                      </TableRow>
                    ))}
                  </TableBody>
                </Table>
              </div>

              {/* Mobile Cards */}
              <div className="space-y-2.5 md:hidden">
                {filtered.map((backup) => (
                  <div
                    key={`${backup.destination}-${backup.path}`}
                    className="rounded-md border bg-card p-3 space-y-2.5"
                  >
                    <div className="flex items-start justify-between gap-2">
                      <div className="min-w-0">
                        <div className="truncate font-mono text-xs font-medium text-foreground">
                          {backup.filename}
                        </div>
                        <div className="mt-1 flex flex-wrap items-center gap-1.5">
                          <Badge variant="secondary" className="font-mono text-[10px]">
                            {backup.destination}
                          </Badge>
                          {backup.encrypted && (
                            <Badge
                              variant="outline"
                              className="gap-1 border-emerald-500/30 bg-emerald-500/10 text-emerald-700 dark:text-emerald-400 text-[10px]"
                            >
                              <ShieldCheck className="size-2.5" />
                              AES-256
                            </Badge>
                          )}
                        </div>
                      </div>
                      <span className="shrink-0 font-mono text-xs tabular-nums text-muted-foreground">
                        {formatBytes(backup.size_bytes)}
                      </span>
                    </div>

                    <div className="text-[11px] text-muted-foreground">
                      {formatDate(backup.mod_time)} · {formatTimeAgo(backup.mod_time)}
                    </div>

                    <div className="flex items-center gap-2 pt-1 border-t">
                      <Button
                        variant="outline"
                        size="sm"
                        onClick={() => onRestore(backup)}
                        className="flex-1 gap-1.5 h-8"
                      >
                        <RotateCcw className="size-3.5" />
                        Restore
                      </Button>
                      <Button
                        variant="outline"
                        size="sm"
                        className="h-8 gap-1.5"
                        render={
                          <a
                            href={getBackupDownloadUrl(
                              databaseName,
                              backup.destination,
                              backup.path
                            )}
                            download={backup.filename}
                          />
                        }
                      >
                        <Download className="size-3.5" />
                        Download
                      </Button>
                      <Button
                        variant="outline"
                        size="icon"
                        className="size-8 text-muted-foreground hover:text-destructive shrink-0"
                        aria-label={`Delete ${backup.filename}`}
                        onClick={() => setPendingDelete(backup)}
                      >
                        <Trash2 className="size-3.5" />
                      </Button>
                    </div>
                  </div>
                ))}
              </div>
            </>
          )}
        </CardContent>
      </Card>

      <AlertDialog
        open={!!pendingDelete}
        onOpenChange={(open) => !open && !deleteMutation.isPending && setPendingDelete(null)}
      >
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>Delete snapshot?</AlertDialogTitle>
            <AlertDialogDescription>
              This permanently removes{' '}
              <span className="font-mono font-medium text-foreground">
                {pendingDelete?.filename}
              </span>{' '}
              from <span className="font-mono">{pendingDelete?.destination}</span>. This action cannot be undone.
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel disabled={deleteMutation.isPending}>Cancel</AlertDialogCancel>
            <AlertDialogAction
              variant="destructive"
              onClick={handleConfirmDelete}
              disabled={deleteMutation.isPending}
            >
              {deleteMutation.isPending ? 'Deleting...' : 'Delete'}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </>
  );
}
