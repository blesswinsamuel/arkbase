import { CheckCircle2, XCircle, Loader2 } from 'lucide-react';
import { Badge } from '@/components/ui/badge';
import { cn } from '@/lib/utils';

interface StatusBadgeProps {
  status: string;
  className?: string;
}

export function StatusBadge({ status, className }: StatusBadgeProps) {
  if (status === 'success') {
    return (
      <Badge
        variant="outline"
        className={cn(
          'gap-1 border-emerald-500/30 bg-emerald-500/10 text-emerald-700 dark:text-emerald-400 font-medium',
          className
        )}
      >
        <CheckCircle2 className="size-3 shrink-0" />
        <span>Success</span>
      </Badge>
    );
  }

  if (status === 'running') {
    return (
      <Badge
        variant="outline"
        className={cn(
          'gap-1 border-amber-500/30 bg-amber-500/10 text-amber-700 dark:text-amber-400 font-medium',
          className
        )}
      >
        <Loader2 className="size-3 shrink-0 animate-spin" />
        <span>Running</span>
      </Badge>
    );
  }

  return (
    <Badge
      variant="outline"
      className={cn(
        'gap-1 border-rose-500/30 bg-rose-500/10 text-rose-700 dark:text-rose-400 font-medium',
        className
      )}
    >
      <XCircle className="size-3 shrink-0" />
      <span>Failed</span>
    </Badge>
  );
}
