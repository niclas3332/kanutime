import { useState } from 'react'

import { useT } from '@/i18n'
import { Button } from '@/components/ui/Form'

/** A read-only snippet with a copy button. Multi-line snippets keep their line breaks. */
export function CopyField({ label, value }: { label?: string; value: string }) {
  const t = useT()
  const [copied, setCopied] = useState(false)
  const multiline = value.includes('\n')

  return (
    <div className="min-w-0 space-y-1">
      {label && <p className="text-xs font-medium text-fg-muted">{label}</p>}
      <div className="flex items-start gap-2">
        <code
          className={
            'min-w-0 flex-1 rounded border border-ink-700 bg-ink-900 px-3 py-1.5 text-xs text-fg ' +
            (multiline ? 'whitespace-pre-wrap break-all' : 'truncate')
          }
          title={value}
        >
          {value}
        </code>
        <Button
          className="shrink-0"
          onClick={() =>
            navigator.clipboard.writeText(value).then(
              () => setCopied(true),
              () => setCopied(false),
            )
          }
        >
          {copied ? t('shareables.copied') : t('shareables.copy')}
        </Button>
      </div>
    </div>
  )
}
