'use client';

import { formatMs } from '@/lib/format';

interface Props {
  ms: number;
  isActive: boolean;
  label?: string;
}

export default function ChessClock({ ms, isActive, label }: Props) {
  const isLow = ms < 10_000 && ms > 0;
  const isDead = ms <= 0;

  return (
    <div className={`flex flex-col items-center rounded-xl px-3 py-2 min-w-[80px] transition-colors
      ${isDead ? 'bg-elevated border border-white/7 text-muted' : isActive ? isLow ? 'bg-danger text-white' : 'bg-accent text-white' : 'bg-elevated border border-white/7 text-secondary'}`}>
      {label && <span className="text-xs font-medium opacity-70 mb-0.5 font-sans">{label}</span>}
      <span className={`font-mono font-bold tabular-nums ${isLow ? 'text-2xl' : 'text-xl'}`}>
        {formatMs(ms)}
      </span>
    </div>
  );
}
