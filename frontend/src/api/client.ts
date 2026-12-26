import createClient from 'openapi-fetch';
import type { paths } from './schema';

export const client = createClient<paths>({ baseUrl: '/' });

export type DatabaseInfo = NonNullable<
  paths['/api/v1/databases']['get']['responses']['200']['content']['application/json']
>[number];
export type DestinationInfo = NonNullable<
  paths['/api/v1/destinations']['get']['responses']['200']['content']['application/json']
>[number];
export type NotificationInfo = NonNullable<
  paths['/api/v1/notifications']['get']['responses']['200']['content']['application/json']
>[number];
export type HistoryResponse =
  paths['/api/v1/history']['get']['responses']['200']['content']['application/json'];
export type HistoryRun = NonNullable<HistoryResponse['runs']>[number];
export type RunDetail =
  paths['/api/v1/history/{id}']['get']['responses']['200']['content']['application/json'];
export type RunLogs =
  paths['/api/v1/history/{id}/logs']['get']['responses']['200']['content']['application/json'];
export type SummaryStats =
  paths['/api/v1/stats']['get']['responses']['200']['content']['application/json'];
export type SystemStatus =
  paths['/api/v1/status']['get']['responses']['200']['content']['application/json'];
export type StorageBackupItem = NonNullable<
  paths['/api/v1/databases/{id}/backups']['get']['responses']['200']['content']['application/json']['backups']
>[number];
export type RestoreBackupResponse =
  paths['/api/v1/databases/{id}/restore']['post']['responses']['200']['content']['application/json'];
export type TestResult =
  paths['/api/v1/databases/{id}/test']['post']['responses']['200']['content']['application/json'];

export function getBackupDownloadUrl(database: string, destination: string, path: string): string {
  const params = new URLSearchParams({ destination, path });
  return `/api/v1/databases/${encodeURIComponent(database)}/backups/download?${params.toString()}`;
}

export function extractApiError(error: unknown, fallback: string): string {
  if (error && typeof error === 'object') {
    const err = error as { detail?: string; title?: string; message?: string };
    return err.detail || err.title || err.message || fallback;
  }
  return fallback;
}
