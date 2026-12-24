const PATHS = {
  bolt: <path d="M13 2.5 4.8 13.4h5.9l-1 8.1 8.5-11.4h-6l0.8-7.6Z" />,
  dashboard: (
    <>
      <rect x="3" y="3" width="7.5" height="9.5" rx="1.6" />
      <rect x="13.5" y="3" width="7.5" height="5.5" rx="1.6" />
      <rect x="13.5" y="11.5" width="7.5" height="9.5" rx="1.6" />
      <rect x="3" y="15.5" width="7.5" height="5.5" rx="1.6" />
    </>
  ),
  users: (
    <>
      <circle cx="9" cy="8" r="3.2" />
      <path d="M2.8 20c.6-3.2 3.1-5 6.2-5s5.6 1.8 6.2 5" />
      <path d="M15.8 5.2a3.2 3.2 0 0 1 0 5.8" />
      <path d="M17.6 15.3c1.9.6 3.3 2.2 3.7 4.7" />
    </>
  ),
  sliders: (
    <>
      <path d="M4 6h8.5M17.5 6H20M4 12h2M10 12h10M4 18h8M17 18h3" />
      <circle cx="15" cy="6" r="2.2" />
      <circle cx="8" cy="12" r="2.2" />
      <circle cx="15" cy="18" r="2.2" />
    </>
  ),
  clock: (
    <>
      <circle cx="12" cy="12" r="9" />
      <path d="M12 7.2V12l3.2 2" />
    </>
  ),
  refresh: (
    <>
      <path d="M20 11a8 8 0 0 0-14.6-3.2M4 4.5v3.8h3.8" />
      <path d="M4 13a8 8 0 0 0 14.6 3.2M20 19.5v-3.8h-3.8" />
    </>
  ),
  mail: (
    <>
      <rect x="3" y="5" width="18" height="14" rx="2.2" />
      <path d="m3.6 7.2 8.4 6 8.4-6" />
    </>
  ),
  play: <path d="M8 5.4v13.2L18.6 12 8 5.4Z" />,
  send: <path d="M21 3 10.5 13.5M21 3l-6.6 18-3.9-7.5L3 9.6 21 3Z" />,
  shield: (
    <>
      <path d="M12 3 4.5 6v5.4c0 4.4 3 8.2 7.5 9.6 4.5-1.4 7.5-5.2 7.5-9.6V6L12 3Z" />
      <path d="m8.8 12 2.2 2.2 4.2-4.4" />
    </>
  ),
  alert: (
    <>
      <path d="M12 3.6 2.9 19.4h18.2L12 3.6Z" />
      <path d="M12 9.4v4.6" />
      <circle cx="12" cy="16.7" r="0.7" fill="currentColor" stroke="none" />
    </>
  ),
  search: (
    <>
      <circle cx="11" cy="11" r="6.5" />
      <path d="m16 16 4.5 4.5" />
    </>
  ),
  x: <path d="M6.5 6.5l11 11M17.5 6.5l-11 11" />,
  check: <path d="m5 12.6 4.4 4.4L19 7.2" />,
  plus: <path d="M12 5v14M5 12h14" />,
  trash: (
    <>
      <path d="M4 7h16M9.2 7V4.6h5.6V7M6.6 7l.9 13h9l.9-13" />
      <path d="M10.2 10.8v5.6M13.8 10.8v5.6" />
    </>
  ),
  inbox: (
    <>
      <path d="M3.5 13.2h5l1.5 2.8h4l1.5-2.8h5" />
      <path d="M5.2 5h13.6l2.2 8.2v5.8H3v-5.8L5.2 5Z" />
    </>
  ),
  calendar: (
    <>
      <rect x="3" y="5" width="18" height="16" rx="2.2" />
      <path d="M3 10h18M8 3v4M16 3v4" />
    </>
  ),
  server: (
    <>
      <rect x="3" y="4" width="18" height="6.5" rx="2" />
      <rect x="3" y="13.5" width="18" height="6.5" rx="2" />
      <path d="M7 7.2h.01M7 16.8h.01" />
    </>
  ),
  activity: <path d="M3 12h4l2.6-7 4.8 14 2.6-7H21" />,
  arrowRight: <path d="M5 12h14M13 6l6 6-6 6" />,
  mapPin: (
    <>
      <path d="M12 21s7-5.4 7-11a7 7 0 1 0-14 0c0 5.6 7 11 7 11Z" />
      <circle cx="12" cy="10" r="2.6" />
    </>
  ),
  lock: (
    <>
      <rect x="4.5" y="10.5" width="15" height="10" rx="2.2" />
      <path d="M8 10.5V7.8a4 4 0 0 1 8 0v2.7" />
      <circle cx="12" cy="15.5" r="1" fill="currentColor" stroke="none" />
    </>
  ),
  logout: (
    <>
      <path d="M9.5 4H6a2 2 0 0 0-2 2v12a2 2 0 0 0 2 2h3.5" />
      <path d="M15 8l4 4-4 4M19 12H9" />
    </>
  ),
  eye: (
    <>
      <path d="M2.5 12S6 5.5 12 5.5 21.5 12 21.5 12 18 18.5 12 18.5 2.5 12 2.5 12Z" />
      <circle cx="12" cy="12" r="3" />
    </>
  ),
  eyeOff: (
    <>
      <path d="M4 4l16 16" />
      <path d="M9.9 5.8A9.6 9.6 0 0 1 12 5.5c6 0 9.5 6.5 9.5 6.5a17 17 0 0 1-2.4 3.3" />
      <path d="M6.4 7.4A16.7 16.7 0 0 0 2.5 12S6 18.5 12 18.5c1 0 1.9-.2 2.8-.5" />
    </>
  ),
  external: (
    <>
      <path d="M14 4h6v6M20 4l-9 9" />
      <path d="M19 13.5V18a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V7a2 2 0 0 1 2-2h4.5" />
    </>
  ),
  info: (
    <>
      <circle cx="12" cy="12" r="9" />
      <path d="M12 11v5" />
      <circle cx="12" cy="7.8" r="0.7" fill="currentColor" stroke="none" />
    </>
  ),
}

export function Icon({ name, size = 18, strokeWidth = 1.8, className = '' }) {
  return (
    <svg
      className={`icon ${className}`}
      width={size}
      height={size}
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth={strokeWidth}
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
      focusable="false"
    >
      {PATHS[name] || null}
    </svg>
  )
}
