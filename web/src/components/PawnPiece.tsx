import React from 'react';

interface PawnPieceProps {
  color: string;
  label: string;
  userName: string;
  isCurrentTurn?: boolean;
  status?: string;
  size?: number;
}

export const PawnPiece: React.FC<PawnPieceProps> = ({
  color,
  label,
  userName,
  isCurrentTurn = false,
  status = 'ACTIVE',
  size = 22,
}) => {
  const height = Math.round(size * 1.25);
  return (
    <div
      className={`inline-flex items-center justify-center select-none pointer-events-none ${
        isCurrentTurn ? 'pawn-turn z-30' : 'z-20'
      }`}
      title={`${userName}${isCurrentTurn ? ' (Sua vez)' : ''} — ${status}`}
      style={{ width: size, height }}
    >
      <svg
        width={size}
        height={height}
        viewBox="0 0 36 45"
        fill="none"
        xmlns="http://www.w3.org/2000/svg"
        style={{ overflow: 'visible', filter: 'drop-shadow(0 2px 3px rgba(28,27,26,0.38))' }}
      >
        <ellipse cx="18" cy="41" rx="11" ry="3" fill="#1C1B1A" fillOpacity="0.28" />
        <path
          d="M9 39C9 33 13 24 15 19H21C23 24 27 33 27 39H9Z"
          fill={color}
          stroke="#FFFFFF"
          strokeWidth="2"
        />
        <rect
          x="13"
          y="16"
          width="10"
          height="3"
          rx="1.5"
          fill={color}
          stroke="#FFFFFF"
          strokeWidth="1.5"
        />
        <circle
          cx="18"
          cy="11"
          r="6.5"
          fill={color}
          stroke={isCurrentTurn ? '#D97706' : '#FFFFFF'}
          strokeWidth={isCurrentTurn ? '2.4' : '2'}
        />
        <text
          x="18"
          y="33"
          textAnchor="middle"
          fill="#FFFFFF"
          fontFamily="Outfit, sans-serif"
          fontSize="11"
          fontWeight="700"
        >
          {label}
        </text>
      </svg>
    </div>
  );
};
