type RingProps = {
  /** 0..1 */
  share: number
  size?: number
  stroke?: number
  color?: string
  track?: string
  label: string
  /** Text in the middle; defaults to the percentage. */
  center?: string
}

/** Share ring (e.g. AI share of the changed lines), value printed in the middle. */
export function Ring({
  share,
  size = 88,
  stroke = 8,
  color = 'var(--color-accent)',
  track = 'var(--color-ink-750)',
  label,
  center,
}: RingProps) {
  const clamped = Math.min(Math.max(share, 0), 1)
  const radius = size / 2 - stroke / 2 - 1
  const circumference = 2 * Math.PI * radius
  const text = center ?? `${Math.round(clamped * 100)}%`

  return (
    <div className="relative shrink-0" style={{ width: size, height: size }} role="img" aria-label={label}>
      <svg width={size} height={size} aria-hidden="true">
        <circle cx={size / 2} cy={size / 2} r={radius} fill="none" stroke={track} strokeWidth={stroke} />
        {clamped > 0 && (
          <circle
            cx={size / 2}
            cy={size / 2}
            r={radius}
            fill="none"
            stroke={color}
            strokeWidth={stroke}
            strokeDasharray={`${circumference * clamped} ${circumference}`}
            strokeLinecap="round"
            transform={`rotate(-90 ${size / 2} ${size / 2})`}
          />
        )}
      </svg>
      <div
        className="tabular absolute inset-0 grid place-items-center font-extrabold text-fg"
        style={{ fontSize: size / 5 }}
      >
        {text}
      </div>
    </div>
  )
}
