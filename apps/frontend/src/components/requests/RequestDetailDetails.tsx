import { Building2, FileText, Mail, MapPin, Phone, User, Users } from 'lucide-react';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import type { VisitRequest } from '@/types/api';

interface RequestDetailsProps {
  request: VisitRequest;
}

export default function RequestDetailDetails({ request }: RequestDetailsProps) {
  return (
    <Card className="space-y-4 p-6">
      {/* Header */}
      <CardHeader className="flex flex-row flex-wrap items-center justify-between gap-2 border-b border-civic-border p-0 pb-3">
        <CardTitle className="flex items-center gap-2 text-base font-extrabold text-civic-dark">
          <FileText className="h-4 w-4 text-civic-muted" />
          <span>Detail Permohonan</span>
        </CardTitle>
        <span className="text-xs font-medium text-civic-muted">Informasi Kontak & Instansi</span>
      </CardHeader>

      <CardContent className="space-y-4 p-0">
        {/* 2-Column Grid */}
        <div className="grid grid-cols-1 gap-3.5 md:grid-cols-2">
          <div className="bg-civic-cardFill min-w-0 space-y-0.5 rounded-2xl border border-civic-border p-3.5">
            <span className="text-label-sm font-semibold text-civic-muted">Email</span>
            <p className="flex min-w-0 items-center gap-2 text-xs font-bold break-all text-civic-dark">
              <Mail className="h-3.5 w-3.5 shrink-0 text-civic-muted" />
              <span className="min-w-0">{request.email}</span>
            </p>
          </div>

          <div className="bg-civic-cardFill min-w-0 space-y-0.5 rounded-2xl border border-civic-border p-3.5">
            <span className="text-label-sm font-semibold text-civic-muted">Kontak Dihubungi</span>
            <p className="flex min-w-0 items-center gap-2 text-xs font-bold break-words text-civic-dark">
              <Phone className="h-3.5 w-3.5 shrink-0 text-civic-muted" />
              <span className="min-w-0">{request.kontak_dihubungi}</span>
            </p>
          </div>

          <div className="bg-civic-cardFill min-w-0 space-y-0.5 rounded-2xl border border-civic-border p-3.5">
            <span className="text-label-sm font-semibold text-civic-muted">Alamat Instansi</span>
            <p className="flex min-w-0 items-center gap-2 text-xs font-bold break-words text-civic-dark">
              <MapPin className="h-3.5 w-3.5 shrink-0 text-civic-muted" />
              <span className="min-w-0">{request.alamat_instansi}</span>
            </p>
          </div>

          <div className="bg-civic-cardFill min-w-0 space-y-0.5 rounded-2xl border border-civic-border p-3.5">
            <span className="text-label-sm font-semibold text-civic-muted">Pimpinan Rombongan</span>
            <p className="flex min-w-0 items-center gap-2 text-xs font-bold break-words text-civic-dark">
              <User className="h-3.5 w-3.5 shrink-0 text-civic-muted" />
              <span className="min-w-0">{request.pimpinan_rombongan || '-'}</span>
            </p>
          </div>

          <div className="bg-civic-cardFill min-w-0 space-y-0.5 rounded-2xl border border-civic-border p-3.5">
            <span className="text-label-sm font-semibold text-civic-muted">Tujuan Instansi</span>
            <p className="flex min-w-0 items-center gap-2 text-xs font-bold break-words text-civic-dark">
              <Building2 className="h-3.5 w-3.5 shrink-0 text-civic-muted" />
              <span className="min-w-0">{request.tujuan_instansi || '-'}</span>
            </p>
          </div>

          <div className="bg-civic-cardFill min-w-0 space-y-0.5 rounded-2xl border border-civic-border p-3.5">
            <span className="text-label-sm font-semibold text-civic-muted">Tujuan Bagian</span>
            <p className="flex min-w-0 items-center gap-2 text-xs font-bold break-words text-civic-dark">
              <Users className="h-3.5 w-3.5 shrink-0 text-civic-muted" />
              <span className="min-w-0">{request.tujuan_bagian || '-'}</span>
            </p>
          </div>
        </div>

        {/* Maksud Kunjungan Note Box */}
        <div className="bg-civic-neutralFill/70 space-y-1 rounded-2xl border border-civic-border p-4">
          <span className="block text-2xs font-extrabold tracking-wider text-civic-dark uppercase">
            Maksud & Tema Kunjungan
          </span>
          <p className="text-xs leading-relaxed font-medium break-words text-civic-dark">
            {request.tema_kunjungan}
          </p>
        </div>
      </CardContent>
    </Card>
  );
}
