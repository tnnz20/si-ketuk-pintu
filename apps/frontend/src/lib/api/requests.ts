import { api } from './client';
import type { ChartPeriod } from '@/types/dashboard';
import type {
  CreateVisitRequestData,
  GraphResponse,
  PaginatedRequestsResponse,
  RequestDetailResponse,
  StatsResponse,
  VisitLetterAttachment,
  VisitLetterType,
  VisitRequest,
} from '@/types/api';

export async function createVisitRequest(
  request: CreateVisitRequestData & { turnstileToken: string },
): Promise<{ token: string; message: string }> {
  const form = new FormData();
  const entries: [string, string | Blob][] = [
    ['turnstile_token', request.turnstileToken],
    ['email', request.email],
    ['nama_instansi', request.nama_instansi],
    ['alamat_instansi', request.alamat_instansi],
    ['tujuan_instansi', request.tujuan_instansi],
    ['tujuan_bagian', request.tujuan_bagian],
    ['tanggal_kunjungan', String(request.tanggal_kunjungan)],
    ['jam_kunjungan', String(request.jam_kunjungan)],
    ['tema_kunjungan', request.tema_kunjungan],
    ['pimpinan_rombongan', request.pimpinan_rombongan],
    ['jumlah_tamu', String(request.jumlah_tamu)],
    ['kontak_dihubungi', request.kontak_dihubungi],
    ['guests', JSON.stringify(request.guests)],
    ['surat_kunjungan', request.surat_kunjungan],
    ['surat_tugas', request.surat_tugas],
  ];
  entries.forEach(([key, value]) => form.append(key, value));
  return api('/api/public/requests', { method: 'POST', body: form });
}

export async function getRequests(
  page = 1,
  pageSize = 20,
  filters?: { search?: string; status?: string; date?: string },
): Promise<PaginatedRequestsResponse> {
  const params = new URLSearchParams({ page: page.toString(), page_size: pageSize.toString() });
  if (filters?.search) params.append('search', filters.search);
  if (filters?.status) params.append('status', filters.status);
  if (filters?.date) params.append('date', filters.date);
  return api(`/api/admin/requests?${params}`);
}

export function getStats(): Promise<StatsResponse> {
  return api('/api/admin/stats');
}

export function getRequestsGraph(params: {
  period: ChartPeriod;
  year: number;
  month?: number;
}): Promise<GraphResponse> {
  const query = new URLSearchParams({ period: params.period, year: String(params.year) });
  if (params.month !== undefined) query.append('month', String(params.month));
  return api(`/api/admin/requests/graph?${query}`);
}

export function deleteRequest(id: string): Promise<{ message: string }> {
  return api(`/api/admin/requests/${id}`, { method: 'DELETE' });
}

export function getRequestById(id: string): Promise<RequestDetailResponse> {
  return api(`/api/admin/requests/${id}`);
}

export function getRequestByToken(token: string): Promise<VisitRequest> {
  return api(`/api/public/requests/${token}`);
}

export function updateStatus(
  id: string,
  status: 'pending' | 'approved' | 'rejected',
): Promise<{ message: string }> {
  return api(`/api/admin/requests/${id}/status`, {
    method: 'PATCH',
    body: JSON.stringify({ status }),
  });
}

export function downloadQR(token: string): Promise<Blob> {
  return api(`/api/public/requests/${token}/qr`);
}

export function uploadApprovalLetter(id: string, blob: Blob): Promise<unknown> {
  const form = new FormData();
  form.append('file', blob, 'surat_persetujuan.pdf');
  return api(`/api/admin/requests/${id}/approval-letter`, { method: 'POST', body: form });
}

export function rescheduleRequest(
  id: string,
  payload: { tanggal_kunjungan: number; jam_kunjungan: number },
): Promise<{ message: string }> {
  return api(`/api/admin/requests/${id}/reschedule`, {
    method: 'PATCH',
    body: JSON.stringify(payload),
  });
}

export function uploadRescheduleLetter(id: string, blob: Blob): Promise<unknown> {
  const form = new FormData();
  form.append('file', blob, 'surat_reschedule.pdf');
  return api(`/api/admin/requests/${id}/reschedule-letter`, { method: 'POST', body: form });
}

export function deleteRescheduleLetter(id: string): Promise<{ message: string }> {
  return api(`/api/admin/requests/${id}/reschedule-letter`, { method: 'DELETE' });
}

export function deleteApprovalLetter(id: string): Promise<{ message: string }> {
  return api(`/api/admin/requests/${id}/approval-letter`, { method: 'DELETE' });
}

export function downloadAttachment(
  id: string,
  type: 'surat_kunjungan' | 'surat_tugas' | 'surat_persetujuan' | 'surat_reschedule',
): Promise<Blob> {
  return api(`/api/admin/requests/${id}/attachments/${type}`);
}

export function replaceRequestAttachment(
  id: string,
  type: VisitLetterType,
  file: File,
): Promise<{ attachment: VisitLetterAttachment }> {
  const form = new FormData();
  form.append('file', file);
  return api(`/api/admin/requests/${id}/attachments/${type}`, {
    method: 'PUT',
    body: form,
  });
}

export function downloadAttachmentByToken(
  token: string,
  type: 'surat_kunjungan' | 'surat_tugas' | 'surat_persetujuan' | 'images' | 'daftar_absen',
  attachmentId?: number,
): Promise<Blob> {
  const suffix = attachmentId === undefined ? '' : `/${attachmentId}`;
  return api(`/api/public/requests/${token}/attachments/${type}${suffix}`);
}
