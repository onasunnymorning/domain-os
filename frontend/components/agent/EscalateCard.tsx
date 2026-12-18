'use client';

import { Card, CardContent, CardFooter, CardHeader, CardTitle } from '@/components/ui/card';
import { AlertTriangle, UserCheck } from 'lucide-react';

// ---------------------------------------------------------------------------
// Props
// ---------------------------------------------------------------------------

interface EscalateCardProps {
  reason: string;
}

// ---------------------------------------------------------------------------
// Component
// ---------------------------------------------------------------------------

export function EscalateCard({ reason }: EscalateCardProps) {
  return (
    <Card className="overflow-hidden border-warning/30 bg-gradient-to-br from-warning/5 to-warning/10 shadow-md transition-shadow hover:shadow-lg">
      <CardHeader className="pb-3">
        <div className="flex items-center gap-2">
          <div className="flex h-8 w-8 items-center justify-center rounded-lg bg-warning/15 text-warning">
            <AlertTriangle className="h-4 w-4" />
          </div>
          <CardTitle className="text-base font-semibold tracking-tight text-warning">
            Escalated to Human Representative
          </CardTitle>
        </div>
      </CardHeader>

      <CardContent className="space-y-3">
        <p className="text-sm leading-relaxed text-foreground/80">{reason}</p>
      </CardContent>

      <CardFooter>
        <div className="flex items-center gap-1.5 text-xs text-warning/70 dark:text-warning/60">
          <UserCheck className="h-3 w-3 shrink-0" />
          <span>A team member will follow up on this request.</span>
        </div>
      </CardFooter>
    </Card>
  );
}
