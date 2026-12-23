import { useContext, useState, type ComponentPropsWithoutRef } from 'react'
import { Input as HeroInput } from '@heroui/react/input'
import { Eye, EyeOff } from '../../app/icons'
import { FieldA11yContext, FieldLabelContext } from './FormField'

export interface InputProps extends Omit<ComponentPropsWithoutRef<typeof HeroInput>, 'value' | 'onChange'> {
  value: string
  onChange: (value: string) => void
  error?: boolean
}

export function Input({ value, onChange, error, className, ...props }: InputProps) {
  const labelId = useContext(FieldLabelContext)
  const fieldA11y = useContext(FieldA11yContext)
  // WEB-09：合并 FormField 的描述 ID/必填/错误语义（显式传入的调用方属性优先）
  const describedBy = props['aria-describedby'] ?? fieldA11y?.describedBy
  const invalid = props['aria-invalid'] ?? (error || (fieldA11y?.invalid ? true : undefined))
  const required = fieldA11y?.required ? true : undefined
  return (
    <HeroInput
      aria-labelledby={labelId}
      {...props}
      value={value}
      onChange={(event) => onChange(event.target.value)}
      aria-describedby={describedBy}
      aria-invalid={invalid}
      aria-required={required}
      className={`${className ?? ''}${error ? ' border-danger ring-danger/20' : ''}`.trim() || undefined}
    />
  )
}

export function PasswordInput({ value, onChange, error, className, ...props }: InputProps) {
  const [visible, setVisible] = useState(false)
  return (
    <div className="relative w-full">
      <Input
        {...props}
        value={value}
        onChange={onChange}
        error={error}
        type={visible ? 'text' : 'password'}
        autoComplete={props.autoComplete ?? 'new-password'}
        className={`w-full pr-10 ${className ?? ''}`}
      />
      <button
        type="button"
        className="absolute end-2 top-1/2 -translate-y-1/2 text-muted"
        aria-label={visible ? '隐藏密码' : '显示密码'}
        onClick={() => setVisible((current) => !current)}
      >
        {visible ? <EyeOff className="size-4" /> : <Eye className="size-4" />}
      </button>
    </div>
  )
}
