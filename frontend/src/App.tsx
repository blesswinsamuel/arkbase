import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { BrowserRouter, Routes, Route, Navigate } from 'react-router';
import { AppShell } from './components/layout/AppShell';
import { DatabasesPage } from './pages/DatabasesPage';
import { DatabaseDetailPage } from './pages/DatabaseDetailPage';
import { HistoryPage } from './pages/HistoryPage';
import { DestinationsPage } from './pages/DestinationsPage';

const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      refetchInterval: 5000,
    },
  },
});

export default function App() {
  return (
    <QueryClientProvider client={queryClient}>
      <BrowserRouter>
        <AppShell>
          <Routes>
            <Route path="/" element={<Navigate to="/databases" replace />} />
            <Route path="/databases" element={<DatabasesPage />} />
            <Route path="/databases/:id" element={<DatabaseDetailPage />} />
            <Route path="/history" element={<HistoryPage />} />
            <Route path="/destinations" element={<DestinationsPage />} />
            <Route path="*" element={<Navigate to="/databases" replace />} />
          </Routes>
        </AppShell>
      </BrowserRouter>
    </QueryClientProvider>
  );
}
