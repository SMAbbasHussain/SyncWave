import React, { useId } from 'react';

export default function AmbientBackdrop({ variant = 'landing' }) {
  const uid = useId().replace(/:/g, '');
  const gradPrimary = `sw-wave-a-${uid}`;
  const gradSecondary = `sw-wave-b-${uid}`;

  return (
    <div className={`sw-ambient sw-ambient--${variant}`} aria-hidden="true">
      <div className="sw-aurora-orb sw-aurora-orb--cyan" />
      <div className="sw-aurora-orb sw-aurora-orb--azure" />
      <div className="sw-aurora-orb sw-aurora-orb--violet" />
      <div className="sw-dot-grid" />

      <svg
        className="sw-signal-wave"
        viewBox="0 0 1440 420"
        fill="none"
        preserveAspectRatio="none"
      >
        <defs>
          <linearGradient id={gradPrimary} x1="0%" y1="0%" x2="100%" y2="0%">
            <stop offset="0%" stopColor="#22d3ee" stopOpacity="0" />
            <stop offset="30%" stopColor="#22d3ee" stopOpacity="0.45" />
            <stop offset="68%" stopColor="#38bdf8" stopOpacity="0.45" />
            <stop offset="100%" stopColor="#818cf8" stopOpacity="0" />
          </linearGradient>
          <linearGradient id={gradSecondary} x1="0%" y1="0%" x2="100%" y2="0%">
            <stop offset="0%" stopColor="#818cf8" stopOpacity="0" />
            <stop offset="40%" stopColor="#38bdf8" stopOpacity="0.28" />
            <stop offset="75%" stopColor="#22d3ee" stopOpacity="0.28" />
            <stop offset="100%" stopColor="#22d3ee" stopOpacity="0" />
          </linearGradient>
        </defs>
        <path
          className="sw-signal-path sw-signal-path--one"
          d="M-60 220 C 200 110, 440 330, 720 210 C 1000 90, 1220 310, 1500 185"
          stroke={`url(#${gradPrimary})`}
          strokeWidth="1.6"
        />
        <path
          className="sw-signal-path sw-signal-path--two"
          d="M-60 260 C 240 350, 500 130, 780 245 C 1060 360, 1260 150, 1500 240"
          stroke={`url(#${gradSecondary})`}
          strokeWidth="1.2"
        />
      </svg>
    </div>
  );
}
