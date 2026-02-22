interface SpinnerProps {
  size?: 'sm' | 'md' | 'lg'
}

const SIZE_STYLES: Record<NonNullable<SpinnerProps['size']>, string> = {
  sm: 'h-4 w-4 border-2',
  md: 'h-6 w-6 border-2',
  lg: 'h-10 w-10 border-4',
}

export function Spinner({ size = 'md' }: SpinnerProps): JSX.Element {
  return (
    <span
      className={`inline-block animate-spin rounded-full border-current border-r-transparent ${SIZE_STYLES[size]}`}
      role="status"
      aria-label="Loading"
    />
  )
}
