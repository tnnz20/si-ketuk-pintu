import { Calendar } from 'lucide-react';
import StatusBadge from '@/components/shared/StatusBadge';
import { Card } from '@/components/ui/card';
import type { VisitRequest } from '@/types/api';
import { formatDate, formatTime } from '@/lib/dateTime';

interface RequestSummaryProps {
  request: VisitRequest;
}

export default function RequestSummary({ request }: RequestSummaryProps) {
  return (
    <Card className="space-y-4 p-6">
      <div className="flex flex-col justify-between gap-4 sm:flex-row sm:items-start">
        <div className="min-w-0 flex-1 space-y-2">
          <div className="flex flex-wrap items-center gap-2">
            <span className="bg-civic-neutralFill rounded-lg border border-civic-border px-2.5 py-1 font-mono text-label-sm font-extrabold tracking-wider text-civic-dark">
              {request.token}
            </span>
            <StatusBadge status={request.status} />
          </div>

          <h2 className="text-2xl leading-snug font-extrabold tracking-tight break-words text-civic-dark sm:text-3xl">
            {request.tema_kunjungan}
          </h2>

          <p className="text-xs font-medium break-words text-civic-muted sm:text-sm">
            Pengirim: <strong className="text-civic-dark">{request.nama_instansi}</strong>
          </p>
        </div>

        {/* Tanggal Kunjungan Box */}
        <div className="bg-civic-cardFill flex shrink-0 items-center gap-3 rounded-2xl border border-civic-border p-3.5">
          <div className="bg-civic-neutralFill flex h-9 w-9 items-center justify-center rounded-xl font-bold text-civic-dark">
            <Calendar className="h-4 w-4" />
          </div>
          <div>
            <p className="text-2xs font-bold tracking-wider text-civic-muted uppercase">
              Tanggal Kunjungan
            </p>
            <p className="text-xs font-extrabold text-civic-dark">
              {formatDate(request.tanggal_kunjungan)} {formatTime(request.jam_kunjungan)}
            </p>
          </div>
        </div>
      </div>
    </Card>
  );
}
