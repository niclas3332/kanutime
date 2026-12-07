type SparklineProps = {
  values: number[]
  /** Accessible summary, also shown as the hover title. */
  label: string
  color?: string
  height?: number
}

/**
 * A single-series trend line for a KPI tile. It carries no axis and no legend: the
 * tile's label names the series, and the title gives the figures on hover.
 */
export function Sparkline({ values, label, color = 'var(--color-accent)', height = 28 }: SparklineProps) {
  if (values.length < 2) return null
  const max = Math.max(...values, 1)
  const points = values
    .map((value, index) => `${(index / (values.length - 1)) * 100},${height - 2 - (value / max) * (height - 4)}`)
    .join(' ')

  return (
    <svg
      width="100%"
      height={height}
      viewBox={`0 0 100 ${height}`}
      preserveAspectRatio="none"
      role="img"
      aria-label={label}
      className="block"
    >
      <title>{label}</title>
      <polyline
        points={points}
        fill="none"
        stroke={color}
        strokeWidth={2}
        strokeLinejoin="round"
        strokeLinecap="round"
        vectorEffect="non-scaling-stroke"
      />
    </svg>
  )
}
