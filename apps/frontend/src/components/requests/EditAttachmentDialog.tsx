import { useState } from 'react';
import { FileText, Upload } from 'lucide-react';
import Dialog from '@/components/shared/Dialog';
import { attachmentLabels } from '@/constants/attachments';
import { formatBytes } from '@/lib/formatBytes';
import type { VisitLetterAttachment } from '@/types/api';

const MAX_PDF_BYTES = 5 * 1024 * 1024; // 5 MB

interface EditAttachmentDialogProps {
  attachment: VisitLetterAttachment;
  onClose: () => void;
  onSubmit: (file: File) => void;
}

export default function EditAttachmentDialog({
  attachment,
  onClose,
  onSubmit,
}: EditAttachmentDialogProps) {
  const [file, setFile] = useState<File>();
  const [error, setError] = useState('');

  const label = attachmentLabels[attachment.attachment_type];

  function handleSelect(event: React.ChangeEvent<HTMLInputElement>) {
    const selected = event.target.files?.[0];
    if (!selected) return;

    const extension = selected.name.slice(selected.name.lastIndexOf('.')).toLowerCase();
    const invalidType = selected.type !== '' && selected.type !== 'application/pdf';
    if (extension !== '.pdf' || invalidType) {
      setError('File harus berformat PDF.');
      setFile(undefined);
      return;
    }
    if (selected.size > MAX_PDF_BYTES) {
      setError('Ukuran file melebihi 5 MB.');
      setFile(undefined);
      return;
    }

    setError('');
    setFile(selected);
  }

  return (
    <Dialog
      open
      title={`Edit ${label}`}
      description="Pilih file PDF baru untuk mengganti dokumen yang terlampir (maksimal 5 MB)."
      onClose={onClose}
      footer={
        <>
          <button
            type="button"
            onClick={onClose}
            className="hover:bg-civic-neutralFill cursor-pointer rounded-xl border border-civic-border bg-civic-surface px-4 py-2 text-xs font-bold text-civic-dark transition-all"
          >
            Batal
          </button>
          <button
            type="button"
            onClick={() => file && onSubmit(file)}
            disabled={!file || Boolean(error)}
            className="hover:bg-civic-darkHover inline-flex cursor-pointer items-center gap-1.5 rounded-xl bg-civic-dark px-4 py-2 text-xs font-extrabold text-white shadow-sm transition-all disabled:cursor-not-allowed disabled:opacity-50"
          >
            <Upload className="h-3.5 w-3.5" />
            Simpan Perubahan
          </button>
        </>
      }
    >
      <div className="min-w-0 space-y-3">
        <div className="bg-civic-cardFill flex min-w-0 items-center gap-2.5 rounded-xl border border-civic-border p-3">
          <FileText className="h-4 w-4 shrink-0 text-civic-muted" />
          <div className="min-w-0 flex-1">
            <p className="text-2xs font-bold text-civic-muted">File saat ini</p>
            <p
              className="truncate text-xs font-bold text-civic-dark"
              title={attachment.original_name}
            >
              {attachment.original_name}
            </p>
          </div>
        </div>

        <input
          type="file"
          accept=".pdf,application/pdf"
          onChange={handleSelect}
          aria-label={`Pilih file pengganti untuk ${label}`}
          className="file:bg-civic-cardFill block w-full max-w-full min-w-0 cursor-pointer rounded-xl border border-civic-border bg-civic-surface p-2.5 text-xs text-civic-dark file:mr-3 file:cursor-pointer file:rounded-lg file:border-0 file:px-3 file:py-1.5 file:text-xs file:font-bold file:text-civic-dark"
        />

        {error && (
          <p
            role="alert"
            className="rounded-xl bg-rose-50 p-2.5 text-2xs font-bold break-words text-rose-700"
          >
            {error}
          </p>
        )}

        {file && !error && (
          <div className="bg-civic-cardFill flex min-w-0 items-center justify-between gap-2 rounded-xl border border-civic-border px-3 py-2 text-2xs font-bold text-civic-dark">
            <span className="min-w-0 truncate" title={file.name}>
              {file.name}
            </span>
            <span className="shrink-0 text-civic-muted">{formatBytes(file.size)}</span>
          </div>
        )}
      </div>
    </Dialog>
  );
}
