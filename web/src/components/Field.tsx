import { useId, type InputHTMLAttributes } from 'react'

// Field is an input with its label and its error message.
// It takes any <input> prop (type, value, onChange, autoFocus...) and passes
// it along as is with {...props}.
type Props = InputHTMLAttributes<HTMLInputElement> & {
  label: string
  error?: string
  hint?: string
}

export function Field({ label, error, hint, ...props }: Props) {
  // useId generates a unique id to join label, input and messages
  // (accessibility: the screen reader reads the error when the input has focus).
  const id = useId()
  const messageId = `${id}-message`

  return (
    <div className="field">
      <label htmlFor={id}>{label}</label>
      <input
        id={id}
        aria-invalid={error ? true : undefined}
        aria-describedby={error || hint ? messageId : undefined}
        {...props}
      />
      {error ? (
        <p id={messageId} className="field__error">
          {error}
        </p>
      ) : hint ? (
        <p id={messageId} className="field__hint">
          {hint}
        </p>
      ) : null}
    </div>
  )
}
