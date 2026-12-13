import { AlertTriangle, Check, CheckCircle2, ChevronRight, Copy, Info, Loader2, X } from 'lucide-react'
import {
  useEffect,
  useState,
  type ButtonHTMLAttributes,
  type InputHTMLAttributes,
  type ReactNode,
  type SelectHTMLAttributes,
  type TextareaHTMLAttributes,
} from 'react'
import { Link } from 'react-router-dom'
import { t } from '@/lib/i18n'
import { cn, fullDate, timeAgo } from '@/lib/utils'

type Variant = 'primary' | 'secondary' | 'ghost' | 'danger'
type Size = 'sm' | 'md'

const variants: Record<Variant, string> = {
  primary: 'bg-brand-500 text-white hover:bg-brand-600 active:bg-brand-700 shadow-sm',
  secondary: 'bg-white text-zinc-800 border border-zinc-300 hover:bg-zinc-50 shadow-sm',
  ghost: 'text-zinc-700 hover:bg-zinc-100',
  danger: 'bg-red-600 text-white hover:bg-red-700 shadow-sm',
}

export function Button({
  variant = 'primary',
  size = 'md',
  loading,
  className,
  children,
  disabled,
  ...rest
}: ButtonHTMLAttributes<HTMLButtonElement> & { variant?: Variant; size?: Size; loading?: boolean }) {
  return (
    <button
      className={cn(
        'inline-flex items-center justify-center gap-1.5 rounded-md font-medium transition-colors focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-brand-500 disabled:pointer-events-none disabled:opacity-50',
        size === 'sm' ? 'h-8 px-3 text-sm' : 'h-9 px-4 text-sm',
        variants[variant],
        className,
      )}
      disabled={disabled || loading}
      {...rest}
    >
      {loading && <Loader2 className="size-4 animate-spin" />}
      {children}
    </button>
  )
}

export function Badge({ children, className, tone = 'neutral' }: { children: ReactNode; className?: string; tone?: 'neutral' | 'green' | 'amber' | 'red' | 'blue' }) {
  const tones = {
    neutral: 'bg-zinc-100 text-zinc-700 border-zinc-200',
    green: 'bg-emerald-50 text-emerald-700 border-emerald-200',
    amber: 'bg-amber-50 text-amber-800 border-amber-200',
    red: 'bg-red-50 text-red-700 border-red-200',
    blue: 'bg-brand-50 text-brand-700 border-brand-200',
  }
  return (
    <span className={cn('inline-flex items-center gap-1 rounded border px-2 py-0.5 text-[13px] leading-5 whitespace-nowrap', tones[tone], className)}>
      {children}
    </span>
  )
}

export function VersionStateBadge({ state }: { state: string }) {
  if (state === 'ACTIVE')
    return (
      <Badge tone="green">
        <CheckCircle2 className="size-3.5" /> {t('state.version.ACTIVE')}
      </Badge>
    )
  if (state === 'REVOKED') return <Badge tone="red">{t('state.version.REVOKED')}</Badge>
  return <Badge tone="amber">{t('state.version.UNRELEASED')}</Badge>
}

export function Card({ children, className }: { children: ReactNode; className?: string }) {
  return <div className={cn('rounded-lg border border-zinc-200 bg-white shadow-sm', className)}>{children}</div>
}

export function Input({ className, ...rest }: InputHTMLAttributes<HTMLInputElement>) {
  return (
    <input
      className={cn(
        'h-9 w-full rounded-md border border-zinc-300 bg-white px-3 text-sm shadow-sm placeholder:text-zinc-400 focus:border-brand-500 focus:ring-2 focus:ring-brand-500/20 focus:outline-none',
        className,
      )}
      {...rest}
    />
  )
}

export function Textarea({ className, ...rest }: TextareaHTMLAttributes<HTMLTextAreaElement>) {
  return (
    <textarea
      className={cn(
        'min-h-24 w-full rounded-md border border-zinc-300 bg-white px-3 py-2 text-sm shadow-sm placeholder:text-zinc-400 focus:border-brand-500 focus:ring-2 focus:ring-brand-500/20 focus:outline-none',
        className,
      )}
      {...rest}
    />
  )
}

export function Select({ className, children, ...rest }: SelectHTMLAttributes<HTMLSelectElement>) {
  return (
    <select
      className={cn(
        'h-9 rounded-md border border-zinc-300 bg-white px-2 text-sm shadow-sm focus:border-brand-500 focus:ring-2 focus:ring-brand-500/20 focus:outline-none',
        className,
      )}
      {...rest}
    >
      {children}
    </select>
  )
}

export function Field({ label, hint, optional, children }: { label: string; hint?: string; optional?: boolean; children: ReactNode }) {
  return (
    <label className="block space-y-1">
      <span className="text-sm font-semibold text-zinc-900">
        {label} {optional && <span className="font-normal text-zinc-500">{t('common.optional')}</span>}
      </span>
      {hint && <span className="block text-[13px] text-zinc-600">{hint}</span>}
      <span className="block pt-1">{children}</span>
    </label>
  )
}

export function Alert({ tone = 'info', title, children, className }: { tone?: 'info' | 'warning' | 'error' | 'success'; title?: string; children?: ReactNode; className?: string }) {
  const styles = {
    info: ['border-violet-200 bg-violet-50', 'text-violet-700', Info],
    warning: ['border-amber-200 bg-amber-50', 'text-amber-800', AlertTriangle],
    error: ['border-red-200 bg-red-50', 'text-red-700', AlertTriangle],
    success: ['border-emerald-200 bg-emerald-50', 'text-emerald-700', CheckCircle2],
  } as const
  const [box, accent, Icon] = styles[tone]
  return (
    <div className={cn('flex gap-3 rounded-lg border p-4 text-sm', box, className)}>
      <Icon className={cn('mt-0.5 size-4 shrink-0', accent)} />
      <div className="space-y-1">
        {title && <div className={cn('font-semibold', accent)}>{title}</div>}
        {children && <div className="text-zinc-700">{children}</div>}
      </div>
    </div>
  )
}

export function Spinner({ className }: { className?: string }) {
  return (
    <div className={cn('flex items-center justify-center py-16 text-zinc-500', className)}>
      <Loader2 className="size-5 animate-spin" />
    </div>
  )
}

export function ErrorState({ error }: { error: unknown }) {
  return <Alert tone="error" title={t('common.somethingWrong')}>{error instanceof Error ? error.message : String(error)}</Alert>
}

export function EmptyState({ title, children, action }: { title: string; children?: ReactNode; action?: ReactNode }) {
  return (
    <div className="mx-auto max-w-lg py-16 text-center">
      <h3 className="text-lg font-semibold">{title}</h3>
      {children && <div className="mt-2 text-zinc-600">{children}</div>}
      {action && <div className="mt-6">{action}</div>}
    </div>
  )
}

export function Breadcrumbs({ items }: { items: { label: string; to?: string }[] }) {
  return (
    <nav className="mb-3 flex flex-wrap items-center gap-1.5 text-sm text-zinc-500">
      {items.map((it, i) => (
        <span key={i} className="flex items-center gap-1.5">
          {i > 0 && <span className="text-zinc-300">/</span>}
          {it.to ? (
            <Link to={it.to} className="hover:text-zinc-900 hover:underline">
              {it.label}
            </Link>
          ) : (
            <span className="text-zinc-800">{it.label}</span>
          )}
        </span>
      ))}
    </nav>
  )
}

export function PageHeader({ title, icon, actions, children }: { title: ReactNode; icon?: ReactNode; actions?: ReactNode; children?: ReactNode }) {
  return (
    <div className="mb-6 flex flex-wrap items-start justify-between gap-4">
      <div className="min-w-0">
        <div className="flex items-center gap-3">
          {icon && <div className="flex size-10 items-center justify-center rounded-md bg-brand-50 text-brand-600">{icon}</div>}
          <h1 className="text-3xl font-bold tracking-tight break-all">{title}</h1>
        </div>
        {children && <div className="mt-2 text-zinc-600">{children}</div>}
      </div>
      {actions && <div className="flex shrink-0 gap-2">{actions}</div>}
    </div>
  )
}

export function SectionTitle({ children, actions }: { children: ReactNode; actions?: ReactNode }) {
  return (
    <div className="mb-4 flex items-center justify-between border-b border-zinc-200 pb-3">
      <h2 className="text-2xl font-semibold">{children}</h2>
      {actions}
    </div>
  )
}

export function TimeAgo({ iso }: { iso?: string }) {
  return (
    <time dateTime={iso} title={fullDate(iso)} className="underline decoration-zinc-300 decoration-dotted underline-offset-4">
      {timeAgo(iso)}
    </time>
  )
}

export function CopyButton({ text, className }: { text: string; className?: string }) {
  const [done, setDone] = useState(false)
  useEffect(() => {
    if (!done) return
    const t = setTimeout(() => setDone(false), 1500)
    return () => clearTimeout(t)
  }, [done])
  return (
    <button
      type="button"
      aria-label={t('common.copy')}
      onClick={() => navigator.clipboard.writeText(text).then(() => setDone(true))}
      className={cn('rounded border border-zinc-600 p-1.5 text-zinc-300 hover:bg-zinc-800 hover:text-white', className)}
    >
      {done ? <Check className="size-4" /> : <Copy className="size-4" />}
    </button>
  )
}

/** secret keeps the text out of session replays. */
export function CodeBlock({ code, secret }: { code: string; secret?: boolean }) {
  return (
    <div className="relative rounded-md bg-ink" data-o2-privacy={secret ? 'hidden' : undefined}>
      <pre className="overflow-x-auto p-4 pr-14 font-mono text-[13px] leading-relaxed whitespace-pre-wrap text-zinc-100">{code}</pre>
      <CopyButton text={code} className="absolute top-3 right-3" />
    </div>
  )
}

export function Table({ children, className }: { children: ReactNode; className?: string }) {
  return (
    <div className={cn('overflow-x-auto rounded-lg border border-zinc-200', className)}>
      <table className="w-full border-collapse text-left text-sm">{children}</table>
    </div>
  )
}

export function Th({ children, className }: { children?: ReactNode; className?: string }) {
  return <th className={cn('border-b border-zinc-200 bg-zinc-50 px-4 py-3 font-semibold text-zinc-800', className)}>{children}</th>
}

export function Td({ children, className }: { children?: ReactNode; className?: string }) {
  return <td className={cn('border-b border-zinc-100 px-4 py-3 align-middle', className)}>{children}</td>
}

/** A modal dialog; renders nothing when closed. */
export function Dialog({ open, onClose, title, children, footer }: { open: boolean; onClose: () => void; title: string; children: ReactNode; footer?: ReactNode }) {
  useEffect(() => {
    if (!open) return
    const onKey = (e: KeyboardEvent) => e.key === 'Escape' && onClose()
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [open, onClose])
  if (!open) return null
  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/40 p-4" onMouseDown={onClose}>
      <div role="dialog" aria-modal="true" className="w-full max-w-lg rounded-lg bg-white shadow-xl" onMouseDown={(e) => e.stopPropagation()}>
        <div className="flex items-center justify-between border-b border-zinc-200 px-5 py-4">
          <h2 className="text-lg font-semibold">{title}</h2>
          <button onClick={onClose} aria-label={t('common.close')} className="rounded p-1 text-zinc-500 hover:bg-zinc-100">
            <X className="size-4" />
          </button>
        </div>
        <div className="space-y-4 px-5 py-4">{children}</div>
        {footer && <div className="flex justify-end gap-2 border-t border-zinc-200 px-5 py-3">{footer}</div>}
      </div>
    </div>
  )
}

/** Asks for confirmation before running a destructive action. */
export function ConfirmButton({
  label,
  title,
  message,
  confirmLabel = t('common.delete'),
  onConfirm,
  variant = 'danger',
  size = 'sm',
}: {
  label: ReactNode
  title: string
  message: ReactNode
  confirmLabel?: string
  onConfirm: () => Promise<unknown>
  variant?: Variant
  size?: Size
}) {
  const [open, setOpen] = useState(false)
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState<unknown>()
  return (
    <>
      <Button variant={variant === 'danger' ? 'secondary' : variant} size={size} onClick={() => setOpen(true)} className={variant === 'danger' ? 'text-red-700' : ''}>
        {label}
      </Button>
      <Dialog
        open={open}
        onClose={() => setOpen(false)}
        title={title}
        footer={
          <>
            <Button variant="secondary" onClick={() => setOpen(false)}>
              {t('common.cancel')}
            </Button>
            <Button
              variant={variant}
              loading={busy}
              onClick={async () => {
                setBusy(true)
                setErr(undefined)
                try {
                  await onConfirm()
                  setOpen(false)
                } catch (e) {
                  setErr(e)
                } finally {
                  setBusy(false)
                }
              }}
            >
              {confirmLabel}
            </Button>
          </>
        }
      >
        <div className="text-sm text-zinc-700">{message}</div>
        {err !== undefined && <ErrorState error={err} />}
      </Dialog>
    </>
  )
}

export function NavItem({ to, active, children }: { to: string; active: boolean; children: ReactNode }) {
  return (
    <Link
      to={to}
      className={cn(
        'relative flex items-center gap-2 rounded-md px-3 py-2 text-[15px] transition-colors',
        active ? 'bg-zinc-100 text-brand-600 before:absolute before:top-0 before:bottom-0 before:-left-3 before:w-1 before:rounded-r before:bg-brand-500' : 'text-zinc-800 hover:bg-zinc-100',
      )}
    >
      {children}
    </Link>
  )
}

export function LinkArrow({ to, children }: { to: string; children: ReactNode }) {
  return (
    <Link to={to} className="inline-flex items-center gap-1 text-sm font-medium text-brand-600 hover:underline">
      {children} <ChevronRight className="size-4" />
    </Link>
  )
}
