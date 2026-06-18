import React from 'react';

export const LogoTextComponent = () => {
  return (
    <div
      className="flex items-center gap-[10px] text-textColor"
      aria-label="Gomposter"
    >
      <svg
        width="34"
        height="34"
        viewBox="0 0 34 34"
        fill="none"
        xmlns="http://www.w3.org/2000/svg"
        className="shrink-0"
      >
        <path
          d="M6.11 5.22C6.01 3.92 5.96 3.27 6.17 2.75C6.36 2.29 6.69 1.91 7.11 1.65C7.59 1.36 8.24 1.31 9.55 1.21L24.02 0.09C25.33 -0.01 25.98 -0.06 26.5 0.15C26.95 0.34 27.33 0.67 27.59 1.09C27.88 1.57 27.93 2.22 28.04 3.53L29.47 22C29.57 23.31 29.62 23.96 29.4 24.48C29.21 24.93 28.88 25.31 28.46 25.57C27.98 25.86 27.33 25.92 26.03 26.02L11.55 27.14C10.25 27.24 9.6 27.29 9.08 27.07C8.62 26.88 8.24 26.55 7.98 26.13C7.69 25.65 7.64 25 7.54 23.7L6.11 5.22Z"
          fill="#612BD3"
        />
        <text
          x="17"
          y="20.5"
          textAnchor="middle"
          fontFamily="Arial, Helvetica, sans-serif"
          fontSize="17"
          fontWeight="800"
          fill="white"
        >
          G
        </text>
      </svg>
      <span className="text-[24px] leading-none font-[800]">Gomposter</span>
    </div>
  );
};
