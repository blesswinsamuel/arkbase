import { useState, type ReactNode } from 'react';
import { NavLink } from 'react-router';
import { Database, Clock, HardDrive, Menu, ShieldCheck } from 'lucide-react';
import { Button } from '@/components/ui/button';
import { Badge } from '@/components/ui/badge';
import { Separator } from '@/components/ui/separator';
import { Sheet, SheetContent, SheetHeader, SheetTitle, SheetTrigger } from '@/components/ui/sheet';
import { Toaster } from '@/components/ui/sonner';
import { ModeToggle } from '@/components/mode-toggle';
import { useTheme } from '@/hooks/use-theme';
import { useStatus } from '@/api/queries';
import { formatUptime } from '@/lib/formatters';
import { cn } from '@/lib/utils';

const navItems = [
  { to: '/databases', label: 'Databases', icon: Database },
  { to: '/history', label: 'History', icon: Clock },
  { to: '/destinations', label: 'Destinations', icon: HardDrive },
];

export function AppShell({ children }: { children: ReactNode }) {
  const [mobileOpen, setMobileOpen] = useState(false);
  const { data: status } = useStatus();
  const { resolvedTheme } = useTheme();

  return (
    <div className="min-h-screen bg-background text-foreground flex flex-col">
      <header className="sticky top-0 z-40 h-14 border-b bg-card/95 backdrop-blur supports-[backdrop-filter]:bg-card/85">
        <div className="mx-auto flex h-full max-w-6xl items-center justify-between gap-4 px-4 sm:px-6">
          {/* Left: Mobile Menu + Brand + Desktop Nav */}
          <div className="flex items-center gap-3 md:gap-6 min-w-0">
            <Sheet open={mobileOpen} onOpenChange={setMobileOpen}>
              <SheetTrigger
                render={
                  <Button
                    variant="ghost"
                    size="icon"
                    className="md:hidden shrink-0 -ml-2"
                    aria-label="Open navigation menu"
                  />
                }
              >
                <Menu className="size-4" />
              </SheetTrigger>
              <SheetContent side="left" className="w-72 p-0 flex flex-col">
                <SheetHeader className="px-5 py-4 border-b">
                  <SheetTitle className="flex items-center gap-2.5 text-base font-semibold tracking-tight">
                    <span className="flex size-7 items-center justify-center rounded-md bg-primary text-primary-foreground">
                      <ShieldCheck className="size-4" />
                    </span>
                    <span>arkbase</span>
                  </SheetTitle>
                </SheetHeader>
                <nav className="flex flex-col gap-1 p-3">
                  {navItems.map(({ to, label, icon: Icon }) => (
                    <NavLink
                      key={to}
                      to={to}
                      onClick={() => setMobileOpen(false)}
                      className={({ isActive }) =>
                        cn(
                          'flex items-center gap-2.5 rounded-md px-3 py-2 text-sm font-medium transition-colors',
                          isActive
                            ? 'bg-accent text-accent-foreground'
                            : 'text-muted-foreground hover:bg-muted hover:text-foreground'
                        )
                      }
                    >
                      <Icon className="size-4 shrink-0" />
                      <span>{label}</span>
                    </NavLink>
                  ))}
                </nav>
                <div className="mt-auto p-4 border-t text-xs text-muted-foreground space-y-2">
                  <div className="flex items-center justify-between">
                    <span className="flex items-center gap-1.5">
                      <span
                        className={cn(
                          'size-2 rounded-full',
                          status?.status === 'healthy' ? 'bg-emerald-500' : 'bg-muted-foreground/40'
                        )}
                      />
                      <span>{status?.status === 'healthy' ? 'Daemon healthy' : 'Connecting...'}</span>
                    </span>
                    <span className="font-mono tabular-nums">v{status?.version || '—'}</span>
                  </div>
                  {status?.uptime_seconds !== undefined && (
                    <div className="flex items-center justify-between text-[11px]">
                      <span>Uptime</span>
                      <span className="font-mono tabular-nums">{formatUptime(status.uptime_seconds)}</span>
                    </div>
                  )}
                </div>
              </SheetContent>
            </Sheet>

            <NavLink to="/databases" className="flex items-center gap-2.5 shrink-0">
              <span className="flex size-7 items-center justify-center rounded-md bg-primary text-primary-foreground shadow-xs">
                <ShieldCheck className="size-4" />
              </span>
              <span className="font-semibold text-sm tracking-tight">arkbase</span>
            </NavLink>

            <Separator orientation="vertical" className="hidden md:block h-5" />

            <nav className="hidden md:flex items-center gap-1">
              {navItems.map(({ to, label, icon: Icon }) => (
                <NavLink
                  key={to}
                  to={to}
                  className={({ isActive }) =>
                    cn(
                      'flex items-center gap-2 rounded-md px-3 py-1.5 text-sm font-medium transition-colors',
                      isActive
                        ? 'bg-accent text-accent-foreground'
                        : 'text-muted-foreground hover:bg-muted/70 hover:text-foreground'
                    )
                  }
                >
                  <Icon className="size-3.5 shrink-0" />
                  <span>{label}</span>
                </NavLink>
              ))}
            </nav>
          </div>

          {/* Right: Health Status + Version + Theme Toggle */}
          <div className="flex items-center gap-2 shrink-0">
            <Badge
              variant="outline"
              className="hidden sm:inline-flex items-center gap-1.5 font-mono text-[11px] font-normal tabular-nums text-muted-foreground"
            >
              <span
                className={cn(
                  'size-1.5 rounded-full',
                  status?.status === 'healthy' ? 'bg-emerald-500' : 'bg-muted-foreground/40'
                )}
              />
              <span>v{status?.version || '—'}</span>
            </Badge>
            <ModeToggle />
          </div>
        </div>
      </header>

      <main className="mx-auto w-full max-w-6xl flex-1 px-4 py-6 sm:px-6 sm:py-8">
        {children}
      </main>

      <Toaster theme={resolvedTheme} position="bottom-right" richColors closeButton />
    </div>
  );
}
