import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query';
import { client, extractApiError } from './client';

export const queryKeys = {
  status: ['status'] as const,
  stats: ['stats'] as const,
  databases: ['databases'] as const,
  destinations: ['destinations'] as const,
  notifications: ['notifications'] as const,
  history: (params: { database?: string; status?: string; page?: number; limit?: number }) =>
    ['history', params] as const,
  timeline: (database: string) => ['history-timeline', database] as const,
  runLogs: (runId: string) => ['run-logs', runId] as const,
  databaseBackups: (database: string) => ['database-backups', database] as const,
};

export function useStatus() {
  return useQuery({
    queryKey: queryKeys.status,
    queryFn: async () => {
      const res = await client.GET('/api/v1/status');
      if (res.error) throw new Error(extractApiError(res.error, 'Failed to load status'));
      return res.data;
    },
  });
}

export function useStats() {
  return useQuery({
    queryKey: queryKeys.stats,
    queryFn: async () => {
      const res = await client.GET('/api/v1/stats');
      if (res.error) throw new Error(extractApiError(res.error, 'Failed to load stats'));
      return res.data;
    },
  });
}

export function useDatabases() {
  return useQuery({
    queryKey: queryKeys.databases,
    queryFn: async () => {
      const res = await client.GET('/api/v1/databases');
      if (res.error) throw new Error(extractApiError(res.error, 'Failed to load databases'));
      return res.data || [];
    },
  });
}

export function useDestinations() {
  return useQuery({
    queryKey: queryKeys.destinations,
    queryFn: async () => {
      const res = await client.GET('/api/v1/destinations');
      if (res.error) throw new Error(extractApiError(res.error, 'Failed to load destinations'));
      return res.data || [];
    },
  });
}

export function useNotifications() {
  return useQuery({
    queryKey: queryKeys.notifications,
    queryFn: async () => {
      const res = await client.GET('/api/v1/notifications');
      if (res.error) throw new Error(extractApiError(res.error, 'Failed to load notifications'));
      return res.data || [];
    },
  });
}

export function useHistory(params: {
  database?: string;
  status?: string;
  page?: number;
  limit?: number;
}) {
  const limit = params.limit ?? 20;
  const page = params.page ?? 1;
  const offset = (page - 1) * limit;

  return useQuery({
    queryKey: queryKeys.history({ ...params, page, limit }),
    queryFn: async () => {
      const res = await client.GET('/api/v1/history', {
        params: {
          query: {
            limit,
            offset,
            database: params.database || undefined,
            status: params.status || undefined,
          },
        },
      });
      if (res.error) throw new Error(extractApiError(res.error, 'Failed to load history'));
      return {
        runs: res.data?.runs || [],
        total: res.data?.total || 0,
      };
    },
  });
}

export function useDatabaseTimeline(database?: string) {
  return useQuery({
    queryKey: queryKeys.timeline(database || ''),
    queryFn: async () => {
      if (!database) return [];
      const res = await client.GET('/api/v1/history', {
        params: { query: { database, limit: 60, offset: 0 } },
      });
      if (res.error) throw new Error(extractApiError(res.error, 'Failed to load timeline'));
      return res.data?.runs || [];
    },
    enabled: !!database,
  });
}

export function useRunLogs(runId?: string | null) {
  return useQuery({
    queryKey: queryKeys.runLogs(runId || ''),
    queryFn: async () => {
      if (!runId) return '';
      const res = await client.GET('/api/v1/history/{id}/logs', {
        params: { path: { id: runId } },
      });
      if (res.error) throw new Error(extractApiError(res.error, 'Failed to load run logs'));
      return res.data?.logs || '';
    },
    enabled: !!runId,
  });
}

export function useDatabaseBackups(database?: string) {
  return useQuery({
    queryKey: queryKeys.databaseBackups(database || ''),
    queryFn: async () => {
      if (!database) return [];
      const res = await client.GET('/api/v1/databases/{id}/backups', {
        params: { path: { id: database } },
      });
      if (res.error) throw new Error(extractApiError(res.error, 'Failed to list backups'));
      return res.data?.backups || [];
    },
    enabled: !!database,
  });
}

export function useTriggerBackup() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async (dbName: string) => {
      const res = await client.POST('/api/v1/databases/{id}/backup', {
        params: { path: { id: dbName } },
      });
      if (res.error) throw new Error(extractApiError(res.error, 'Failed to start backup'));
      return res.data;
    },
    onSuccess: (_data, dbName) => {
      qc.invalidateQueries({ queryKey: queryKeys.databases });
      qc.invalidateQueries({ queryKey: queryKeys.stats });
      qc.invalidateQueries({ queryKey: ['history'] });
      qc.invalidateQueries({ queryKey: queryKeys.timeline(dbName) });
      qc.invalidateQueries({ queryKey: queryKeys.databaseBackups(dbName) });
    },
  });
}

export function useTestDatabase() {
  return useMutation({
    mutationFn: async (dbName: string) => {
      const res = await client.POST('/api/v1/databases/{id}/test', {
        params: { path: { id: dbName } },
      });
      if (res.error) throw new Error(extractApiError(res.error, 'Connection test failed'));
      return res.data;
    },
  });
}

export function useTestDestination() {
  return useMutation({
    mutationFn: async (destName: string) => {
      const res = await client.POST('/api/v1/destinations/{name}/test', {
        params: { path: { name: destName } },
      });
      if (res.error) throw new Error(extractApiError(res.error, 'Destination test failed'));
      return res.data;
    },
  });
}

export function useTestNotification() {
  return useMutation({
    mutationFn: async (name: string) => {
      const res = await client.POST('/api/v1/notifications/{name}/test', {
        params: { path: { name } },
      });
      if (res.error) throw new Error(extractApiError(res.error, 'Notification test failed'));
      return res.data;
    },
  });
}

export function useDeleteBackup(database: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async (args: { destination: string; path: string }) => {
      const res = await client.DELETE('/api/v1/databases/{id}/backups', {
        params: {
          path: { id: database },
          query: { destination: args.destination, path: args.path },
        },
      });
      if (res.error) throw new Error(extractApiError(res.error, 'Failed to delete backup'));
      return res.data;
    },
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: queryKeys.databaseBackups(database) });
    },
  });
}
