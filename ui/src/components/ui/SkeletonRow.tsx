interface SkeletonRowProps {
  cols?: number
}

export function SkeletonRow({ cols = 4 }: SkeletonRowProps): JSX.Element {
  return (
    <tr className="animate-pulse">
      {Array.from({ length: cols }).map((_, i) => (
        <td key={i} className="px-4 py-3">
          <div className="h-4 rounded bg-gray-200" />
        </td>
      ))}
    </tr>
  )
}

export function SkeletonTable({
  rows = 4,
  cols = 4,
}: {
  rows?: number
  cols?: number
}): JSX.Element {
  return (
    <>
      {Array.from({ length: rows }).map((_, i) => (
        <SkeletonRow key={i} cols={cols} />
      ))}
    </>
  )
}
