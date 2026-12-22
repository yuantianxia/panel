import type { ComponentType, ReactNode } from 'react'

export function WorkspacePanel({ title, description, icon: Icon, actions, footer, flush, dense, children }: {
  title?: ReactNode
  description?: ReactNode
  icon?: ComponentType<{ className?: string }>
  actions?: ReactNode
  footer?: ReactNode
  flush?: boolean
  dense?: boolean
  children: ReactNode
}) {
  return (
    <section className="flex min-w-0 flex-col overflow-hidden rounded-2xl border border-separator bg-surface shadow-[var(--card-shadow)]">
      {title || actions ? (
        <header className={`flex flex-wrap items-center justify-between gap-4 border-b border-separator ${dense ? 'px-4 py-3' : 'px-5 py-4'}`}>
          <div className="flex min-w-0 items-center gap-3">
            {Icon ? <span className="grid size-10 shrink-0 place-items-center rounded-xl bg-accent-soft text-accent"><Icon className="size-5" /></span> : null}
            <div className="min-w-0">
              {title ? <h2 className="text-[15px] font-semibold leading-5 text-foreground">{title}</h2> : null}
              {description ? <p className="mt-1 text-[13px] leading-5 text-muted">{description}</p> : null}
            </div>
          </div>
          {actions ? <div className="flex flex-wrap items-center gap-2">{actions}</div> : null}
        </header>
      ) : null}
      <div className={flush ? 'min-w-0' : `flex min-w-0 flex-col gap-4 ${dense ? 'p-4' : 'p-5'}`}>{children}</div>
      {footer ? <footer className="flex flex-wrap items-center justify-end gap-2 border-t border-separator px-5 py-3">{footer}</footer> : null}
    </section>
  )
}

/**
 * 等价旧版 UiChip：小徽标（默认描边灰底，tone 可选），mono 时等宽字号收一档。
 * kit 未提供 Chip 组件，这里按 ui.css 的 .ui-chip 语义用 Tailwind 复刻。
 */
const chipTones = {
  default: 'border-separator bg-surface-secondary text-muted',
  primary: 'border-accent/40 bg-accent-soft text-accent',
  ok: 'border-success/30 bg-success-soft text-success',
  warn: 'border-warning/30 bg-warning-soft text-warning',
  danger: 'border-danger/30 bg-danger-soft text-danger'
} as const

export function Chip({ children, tone = 'default', mono = true }: {
  children?: ReactNode
  tone?: keyof typeof chipTones
  mono?: boolean
}) {
  return (
    <span
      className={`inline-flex h-[22px] items-center whitespace-nowrap rounded-[3px] border px-2 text-xs ${
        chipTones[tone]
      } ${mono ? 'font-mono text-[11px] tabular-nums' : ''}`}
    >
      {children}
    </span>
  )
}

/** 等价旧版 UiAvatar（text 模式）：取首字符大写，主色底。 */
export function TemplateAvatar({ text, className = '' }: { text: string; className?: string }) {
  const chars = Array.from(String(text || '').trim())
  const initial = chars.length ? chars[0].toUpperCase() : ''
  return (
    <span className={`grid size-10 shrink-0 place-items-center rounded-xl bg-accent-soft text-sm font-semibold text-accent ${className}`}>
      {initial}
    </span>
  )
}
