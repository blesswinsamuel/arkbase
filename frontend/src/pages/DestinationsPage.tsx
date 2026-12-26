import { toast } from 'sonner';
import {
  Bell,
  HardDrive,
  Layers,
  Loader2,
  PlugZap,
  Send,
  ShieldCheck,
  ShieldOff,
} from 'lucide-react';
import {
  useDestinations,
  useNotifications,
  useTestDestination,
  useTestNotification,
} from '@/api/queries';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Separator } from '@/components/ui/separator';
import { Skeleton } from '@/components/ui/skeleton';
import { PageHeader } from '@/components/layout/PageHeader';
import { EmptyState } from '@/components/shared/EmptyState';

export function DestinationsPage() {
  const { data: destinations = [], isLoading: loadingDests } = useDestinations();
  const { data: notifications = [], isLoading: loadingNotifs } = useNotifications();
  const testDest = useTestDestination();
  const testNotif = useTestNotification();

  const handleTestDest = async (name: string) => {
    try {
      const res = await testDest.mutateAsync(name);
      if (res?.ok) {
        toast.success(`${name} is reachable (${res.latency_ms}ms)`);
      } else {
        toast.error(`${name}: ${res?.message || 'Test failed'}`);
      }
    } catch (err) {
      toast.error(err instanceof Error ? err.message : `Failed to test ${name}`);
    }
  };

  const handleTestNotif = async (name: string) => {
    try {
      const res = await testNotif.mutateAsync(name);
      if (res?.ok) {
        toast.success(`Test alert sent to ${name} (${res.latency_ms}ms)`);
      } else {
        toast.error(`${name}: ${res?.message || 'Delivery failed'}`);
      }
    } catch (err) {
      toast.error(err instanceof Error ? err.message : `Failed to send test alert to ${name}`);
    }
  };

  return (
    <div className="space-y-8">
      {/* Storage Destinations Section */}
      <section className="space-y-4">
        <PageHeader
          title="Storage Destinations"
          description="Configured local filesystems and S3-compatible buckets with encryption and retention policies."
        />

        {loadingDests ? (
          <div className="grid gap-4 md:grid-cols-2">
            {Array.from({ length: 2 }).map((_, i) => (
              <Skeleton key={i} className="h-44 w-full" />
            ))}
          </div>
        ) : destinations.length === 0 ? (
          <EmptyState
            icon={HardDrive}
            title="No storage destinations configured"
            description="Define at least one destination under destinations: in config.yaml."
          />
        ) : (
          <div className="grid gap-4 md:grid-cols-2">
            {destinations.map((dest) => {
              const testing = testDest.isPending && testDest.variables === dest.name;
              const retention = dest.retention;

              return (
                <Card key={dest.name} className="flex flex-col">
                  <CardHeader className="pb-3">
                    <div className="flex items-start justify-between gap-2">
                      <div className="min-w-0">
                        <CardTitle className="flex items-center gap-2 text-sm font-semibold">
                          <HardDrive className="size-4 text-primary shrink-0" />
                          <span className="truncate">{dest.name}</span>
                        </CardTitle>
                        <CardDescription className="mt-1 font-mono text-[11px] break-all">
                          {dest.path}
                        </CardDescription>
                      </div>
                      <Badge variant="outline" className="uppercase font-mono text-[10px] shrink-0">
                        {dest.type}
                      </Badge>
                    </div>
                  </CardHeader>

                  <CardContent className="flex-1 flex flex-col gap-3 text-xs">
                    {dest.type === 's3' && (
                      <div className="rounded-md border bg-muted/30 p-2.5 font-mono text-[11px] space-y-1 text-muted-foreground">
                        <div>
                          Bucket: <span className="text-foreground">{dest.bucket}</span>
                        </div>
                        <div>
                          Endpoint:{' '}
                          <span className="text-foreground">
                            {dest.endpoint || 's3.amazonaws.com'}
                          </span>
                        </div>
                        {dest.region && (
                          <div>
                            Region: <span className="text-foreground">{dest.region}</span>
                          </div>
                        )}
                      </div>
                    )}

                    <div className="flex items-center gap-2">
                      {dest.encrypted ? (
                        <>
                          <ShieldCheck className="size-4 text-emerald-600 dark:text-emerald-400 shrink-0" />
                          <span className="text-foreground">AES-256-GCM encryption enabled</span>
                        </>
                      ) : (
                        <>
                          <ShieldOff className="size-4 text-muted-foreground shrink-0" />
                          <span className="text-muted-foreground">Unencrypted storage</span>
                        </>
                      )}
                    </div>

                    {retention && (
                      <>
                        <Separator />
                        <div className="space-y-2">
                          <div className="flex items-center gap-1.5 text-[11px] font-medium text-muted-foreground">
                            <Layers className="size-3.5" />
                            <span>GFS Retention</span>
                          </div>
                          <div className="flex flex-wrap gap-1.5 font-mono text-[11px]">
                            {retention.keep_last > 0 && (
                              <Badge variant="secondary">last {retention.keep_last}</Badge>
                            )}
                            {retention.hourly > 0 && (
                              <Badge variant="secondary">{retention.hourly}h</Badge>
                            )}
                            {retention.daily > 0 && (
                              <Badge variant="secondary">{retention.daily}d</Badge>
                            )}
                            {retention.weekly > 0 && (
                              <Badge variant="secondary">{retention.weekly}w</Badge>
                            )}
                            {retention.monthly > 0 && (
                              <Badge variant="secondary">{retention.monthly}mo</Badge>
                            )}
                            {retention.yearly > 0 && (
                              <Badge variant="secondary">{retention.yearly}y</Badge>
                            )}
                          </div>
                        </div>
                      </>
                    )}

                    <div className="mt-auto pt-2 flex justify-end">
                      <Button
                        variant="outline"
                        size="sm"
                        disabled={testing}
                        onClick={() => handleTestDest(dest.name)}
                        className="gap-1.5"
                      >
                        {testing ? (
                          <>
                            <Loader2 className="size-3.5 animate-spin" />
                            <span>Testing...</span>
                          </>
                        ) : (
                          <>
                            <PlugZap className="size-3.5" />
                            <span>Test Destination</span>
                          </>
                        )}
                      </Button>
                    </div>
                  </CardContent>
                </Card>
              );
            })}
          </div>
        )}
      </section>

      <Separator />

      {/* Notification Channels Section */}
      <section className="space-y-4">
        <div>
          <h2 className="text-lg font-semibold tracking-tight">Notification Channels</h2>
          <p className="text-sm text-muted-foreground">
            Configured alert webhooks and chat integrations (secrets redacted).
          </p>
        </div>

        {loadingNotifs ? (
          <Skeleton className="h-24 w-full" />
        ) : notifications.length === 0 ? (
          <EmptyState
            icon={Bell}
            title="No notification channels configured"
            description="Add webhook, Discord, or Telegram entries under notifications: in config.yaml."
          />
        ) : (
          <div className="grid gap-3 md:grid-cols-2">
            {notifications.map((n) => {
              const testing = testNotif.isPending && testNotif.variables === n.name;
              return (
                <Card key={n.name}>
                  <CardContent className="pt-4 flex flex-col sm:flex-row sm:items-center justify-between gap-3">
                    <div className="min-w-0 space-y-1.5">
                      <div className="flex items-center gap-2">
                        <Bell className="size-4 text-primary shrink-0" />
                        <span className="font-medium text-sm truncate">{n.name}</span>
                        <Badge variant="outline" className="uppercase font-mono text-[10px]">
                          {n.type}
                        </Badge>
                      </div>
                      <div className="flex flex-wrap items-center gap-1 text-[11px] text-muted-foreground">
                        <span>Events:</span>
                        {n.on_events?.map((ev) => (
                          <Badge key={ev} variant="secondary" className="font-mono text-[10px]">
                            {ev}
                          </Badge>
                        ))}
                      </div>
                    </div>

                    <Button
                      variant="outline"
                      size="sm"
                      disabled={testing}
                      onClick={() => handleTestNotif(n.name)}
                      className="gap-1.5 self-start sm:self-center shrink-0"
                    >
                      {testing ? (
                        <>
                          <Loader2 className="size-3.5 animate-spin" />
                          <span>Sending...</span>
                        </>
                      ) : (
                        <>
                          <Send className="size-3.5" />
                          <span>Send Test</span>
                        </>
                      )}
                    </Button>
                  </CardContent>
                </Card>
              );
            })}
          </div>
        )}
      </section>
    </div>
  );
}
