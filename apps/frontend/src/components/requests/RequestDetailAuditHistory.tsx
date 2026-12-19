import { History } from 'lucide-react';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import type { AuditEvent } from '@/types/api';
import { formatDateTime } from '@/lib/dateTime';

interface RequestAuditHistoryProps {
  events: AuditEvent[];
}

const actionLabels: Record<string, string> = {
  request_submitted: 'Permohonan dikirim',
  status_changed: 'Status diubah',
  schedule_rescheduled: 'Jadwal kunjungan diubah',
  approval_letter_uploaded: 'Surat persetujuan diunggah',
  reschedule_letter_uploaded: 'Surat penjadwalan ulang diunggah',
  documentation_uploaded: 'Dokumentasi diunggah',
  attendance_uploaded: 'Daftar absen diunggah',
  attachment_updated: 'Dokumen lampiran diperbarui',
};

const actorLabels: Record<string, string> = {
  visitor: 'Pemohon',
  administrator: 'Administrator',
  guest: 'Pemohon',
  admin: 'Admin',
  system: 'Sistem',
};

export default function RequestDetailAuditHistory({ events }: RequestAuditHistoryProps) {
  return (
    <Card className="space-y-4 p-6">
      {/* Header */}
      <CardHeader className="border-b border-civic-border p-0 pb-3">
        <CardTitle className="flex items-center gap-2 text-sm font-extrabold text-civic-dark">
          <History className="h-4 w-4 text-civic-muted" />
          <span>Riwayat Audit</span>
        </CardTitle>
      </CardHeader>

      {/* Timeline */}
      <CardContent className="relative space-y-4 p-0 pl-6 before:absolute before:top-1.5 before:bottom-1.5 before:left-2.5 before:w-0.5 before:bg-civic-border">
        {events.length === 0 ? (
          <p className="text-xs text-civic-muted">Belum ada riwayat tercatat.</p>
        ) : (
          events.map((event, idx) => {
            const isLatest = idx === 0;
            return (
              <div key={event.id || idx} className="relative">
                {/* Node dot */}
                <div
                  className={`absolute top-1 -left-5.25 h-2.5 w-2.5 rounded-full ring-4 ring-white ${
                    isLatest ? 'bg-civic-dark' : 'bg-civic-muted'
                  }`}
                />
                <p className="text-xs font-extrabold text-civic-dark capitalize">
                  {actionLabels[event.action] || event.action.replaceAll('_', ' ')}
                </p>
                <p className="mt-0.5 text-2xs font-medium text-civic-muted">
                  {formatDateTime(event.occurred_at)} • oleh{' '}
                  <span className="font-bold text-civic-dark">
                    {actorLabels[event.actor_type] || event.actor_type}
                  </span>
                </p>
              </div>
            );
          })
        )}
      </CardContent>
    </Card>
  );
}
