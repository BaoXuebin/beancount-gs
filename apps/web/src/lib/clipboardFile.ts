export function extractFileFromTransfer(data: DataTransfer | null | undefined): File | null {
  if (!data) return null
  if (data.files && data.files.length > 0) return data.files[0]
  if (data.items) {
    for (const item of Array.from(data.items)) {
      if (item.kind === 'file') {
        const file = item.getAsFile()
        if (file) return file
      }
    }
  }
  return null
}

export async function normalizeReceiptFile(raw: File): Promise<File> {
  if (raw.type.startsWith('image/') && raw.type !== 'image/png' && raw.type !== 'image/jpeg') {
    try {
      const bitmap = await createImageBitmap(raw)
      try {
        const canvas = document.createElement('canvas')
        canvas.width = bitmap.width
        canvas.height = bitmap.height
        const ctx = canvas.getContext('2d')
        if (ctx) {
          ctx.drawImage(bitmap, 0, 0)
          const blob = await new Promise<Blob | null>(resolve => canvas.toBlob(resolve, 'image/png'))
          if (blob) {
            const baseName = raw.name ? raw.name.replace(/\.[^.]+$/, '') : 'pasted-image'
            return new File([blob], `${baseName}.png`, { type: 'image/png', lastModified: Date.now() })
          }
        }
      } finally {
        bitmap.close()
      }
    } catch {
      // Fall back to original file and let server validate.
    }
  }
  if (!raw.name) {
    const ext = raw.type === 'image/jpeg' ? '.jpg' : raw.type === 'image/png' ? '.png' : raw.type === 'application/pdf' ? '.pdf' : ''
    return new File([raw], `pasted-file${ext}`, { type: raw.type, lastModified: raw.lastModified || Date.now() })
  }
  return raw
}

export function formatFileSize(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`
  return `${(bytes / (1024 * 1024)).toFixed(2)} MB`
}
