/* Shared frame for Momo MyGo interface design drafts (v0.2).
   Draws window chrome (sidebar / rail / top tabs; Windows glyphs or macOS
   traffic lights), Lucide line icons, unified Momo peach mark & crisp
   monochrome tray/menu-bar template glyph, synthetic geometric posters,
   per-OS wording, first-run illustrations, lightweight interactive toggles,
   and a reviewer bar (hidden with ?shot).
   Query: ?os=win|mac&theme=light|dark&nav=sidebar|rail|tabs&accent=blue|peach&privacy=0|1 */
(function () {
  const q = new URLSearchParams(location.search);
  const body = document.body;
  const os = body.dataset.osForce || q.get('os') || body.dataset.os || 'mac';
  const theme = q.get('theme') || 'dark';
  const accent = q.get('accent') || 'blue';
  const privacy = q.get('privacy') === '1' || body.dataset.privacyForce === '1';
  const shell = body.dataset.shell || 'main'; // main | setup | none
  const nav = shell === 'main' ? (q.get('nav') || body.dataset.nav || 'sidebar') : shell;
  const root = document.documentElement;
  root.classList.add('os-' + os, 'theme-' + theme, 'nav-' + nav);
  if (accent === 'peach') root.classList.add('accent-peach');
  if (privacy) root.classList.add('privacy');

  // Lucide line icons (ISC), 24x24 viewBox, plus crisp ±10s transport icons.
  const I = {
    sidebar: '<rect width="18" height="18" x="3" y="3" rx="2"/><path d="M9 3v18"/>',
    plus: '<path d="M5 12h14"/><path d="M12 5v14"/>',
    home: '<path d="M15 21v-8a1 1 0 0 0-1-1h-4a1 1 0 0 0-1 1v8"/><path d="M3 10a2 2 0 0 1 .709-1.528l7-5.999a2 2 0 0 1 2.582 0l7 5.999A2 2 0 0 1 21 10v9a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"/>',
    film: '<rect width="18" height="18" x="3" y="3" rx="2"/><path d="M7 3v18M17 3v18M3 7.5h4M17 7.5h4M3 12h18M3 16.5h4M17 16.5h4"/>',
    grid: '<rect width="7" height="7" x="3" y="3" rx="1"/><rect width="7" height="7" x="14" y="3" rx="1"/><rect width="7" height="7" x="14" y="14" rx="1"/><rect width="7" height="7" x="3" y="14" rx="1"/>',
    list: '<path d="M8 6h13M8 12h13M8 18h13M3 6h.01M3 12h.01M3 18h.01"/>',
    compass: '<circle cx="12" cy="12" r="10"/><polygon points="16.24 7.76 14.12 14.12 7.76 16.24 9.88 9.88 16.24 7.76"/>',
    heart: '<path d="M19 14c1.49-1.46 3-3.21 3-5.5A5.5 5.5 0 0 0 16.5 3c-1.76 0-3 .5-4.5 2-1.5-1.5-2.74-2-4.5-2A5.5 5.5 0 0 0 2 8.5c0 2.3 1.5 4.05 3 5.5l7 7Z"/>',
    star: '<polygon points="12 2 15.09 8.26 22 9.27 17 14.14 18.18 21.02 12 17.77 5.82 21.02 7 14.14 2 9.27 8.91 8.26 12 2"/>',
    clock: '<circle cx="12" cy="12" r="10"/><path d="M12 6v6l4 2"/>',
    history: '<path d="M3 12a9 9 0 1 0 9-9 9.75 9.75 0 0 0-6.74 2.74L3 8"/><path d="M3 3v5h5"/><path d="M12 7v5l4 2"/>',
    search: '<circle cx="11" cy="11" r="8"/><path d="m21 21-4.3-4.3"/>',
    sun: '<circle cx="12" cy="12" r="4"/><path d="M12 2v2M12 20v2M4.93 4.93l1.41 1.41M17.66 17.66l1.41 1.41M2 12h2M20 12h2M6.34 17.66l-1.41 1.41M19.07 4.93l-1.41 1.41"/>',
    moon: '<path d="M12 3a6 6 0 0 0 9 9 9 9 0 1 1-9-9Z"/>',
    gear: '<path d="M12.22 2h-.44a2 2 0 0 0-2 2v.18a2 2 0 0 1-1 1.73l-.43.25a2 2 0 0 1-2 0l-.15-.08a2 2 0 0 0-2.73.73l-.22.38a2 2 0 0 0 .73 2.73l.15.1a2 2 0 0 1 1 1.72v.51a2 2 0 0 1-1 1.74l-.15.09a2 2 0 0 0-.73 2.73l.22.38a2 2 0 0 0 2.73.73l.15-.08a2 2 0 0 1 2 0l.43.25a2 2 0 0 1 1 1.73V20a2 2 0 0 0 2 2h.44a2 2 0 0 0 2-2v-.18a2 2 0 0 1 1-1.73l.43-.25a2 2 0 0 1 2 0l.15.08a2 2 0 0 0 2.73-.73l.22-.39a2 2 0 0 0-.73-2.73l-.15-.08a2 2 0 0 1-1-1.74v-.5a2 2 0 0 1 1-1.74l.15-.09a2 2 0 0 0 .73-2.73l-.22-.38a2 2 0 0 0-2.73-.73l-.15.08a2 2 0 0 1-2 0l-.43-.25a2 2 0 0 1-1-1.73V4a2 2 0 0 0-2-2z"/><circle cx="12" cy="12" r="3"/>',
    eye: '<path d="M2.062 12.348a1 1 0 0 1 0-.696 10.75 10.75 0 0 1 19.876 0 1 1 0 0 1 0 .696 10.75 10.75 0 0 1-19.876 0"/><circle cx="12" cy="12" r="3"/>',
    'eye-off': '<path d="M10.733 5.076a10.744 10.744 0 0 1 11.205 6.575 1 1 0 0 1 0 .696 10.747 10.747 0 0 1-1.444 2.49"/><path d="M14.084 14.158a3 3 0 0 1-4.242-4.242"/><path d="M17.479 17.499a10.75 10.75 0 0 1-15.417-5.151 1 1 0 0 1 0-.696 10.75 10.75 0 0 1 4.446-5.143"/><path d="m2 2 20 20"/>',
    lock: '<rect width="18" height="11" x="3" y="11" rx="2" ry="2"/><path d="M7 11V7a5 5 0 0 1 10 0v4"/>',
    unlock: '<rect width="18" height="11" x="3" y="11" rx="2" ry="2"/><path d="M7 11V7a5 5 0 0 1 9.9-1"/>',
    shield: '<path d="M20 13c0 5-3.5 7.5-7.66 8.95a1 1 0 0 1-.67-.01C7.5 20.5 4 18 4 13V6a1 1 0 0 1 1-1c2 0 4.5-1.2 6.24-2.72a1.17 1.17 0 0 1 1.52 0C14.51 3.81 17 5 19 5a1 1 0 0 1 1 1z"/>',
    'shield-check': '<path d="M20 13c0 5-3.5 7.5-7.66 8.95a1 1 0 0 1-.67-.01C7.5 20.5 4 18 4 13V6a1 1 0 0 1 1-1c2 0 4.5-1.2 6.24-2.72a1.17 1.17 0 0 1 1.52 0C14.51 3.81 17 5 19 5a1 1 0 0 1 1 1z"/><path d="m9 12 2 2 4-4"/>',
    key: '<path d="M2.586 17.414A2 2 0 0 0 2 18.828V21a1 1 0 0 0 1 1h3a1 1 0 0 0 1-1v-1a1 1 0 0 1 1-1h1a1 1 0 0 0 1-1v-1a1 1 0 0 1 1-1h.172a2 2 0 0 0 1.414-.586l.814-.814a6.5 6.5 0 1 0-4-4z"/><circle cx="16.5" cy="7.5" r=".5" fill="currentColor"/>',
    fingerprint: '<path d="M12 10a2 2 0 0 0-2 2c0 1.02-.1 2.51-.26 4"/><path d="M14 13.12c0 2.38 0 6.38-1 8.88"/><path d="M17.29 21.02c.12-.6.43-2.3.5-3.02"/><path d="M2 12a10 10 0 0 1 18-6"/><path d="M2 16h.01"/><path d="M21.8 16c.2-2 .131-5.354 0-6"/><path d="M5 19.5C5.5 18 6 15 6 12a6 6 0 0 1 .34-2"/><path d="M8.65 22c.21-.66.45-1.32.57-2"/><path d="M9 6.8a6 6 0 0 1 9 5.2v2"/>',
    folder: '<path d="M20 20a2 2 0 0 0 2-2V8a2 2 0 0 0-2-2h-7.9a2 2 0 0 1-1.69-.9L9.6 3.9A2 2 0 0 0 7.93 3H4a2 2 0 0 0-2 2v13a2 2 0 0 0 2 2Z"/>',
    'folder-open': '<path d="m6 14 1.5-2.9A2 2 0 0 1 9.24 10H20a2 2 0 0 1 1.94 2.5l-1.54 6a2 2 0 0 1-1.95 1.5H4a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h3.9a2 2 0 0 1 1.69.9l.81 1.2a2 2 0 0 0 1.67.9H18a2 2 0 0 1 2 2v2"/>',
    'folder-tree': '<path d="M20 10a1 1 0 0 0 1-1V6a1 1 0 0 0-1-1h-2.5a1 1 0 0 1-.8-.4l-.9-1.2A1 1 0 0 0 15 3h-2a1 1 0 0 0-1 1v5a1 1 0 0 0 1 1Z"/><path d="M20 21a1 1 0 0 0 1-1v-3a1 1 0 0 0-1-1h-2.9a1 1 0 0 1-.88-.55l-.42-.85a1 1 0 0 0-.92-.6H13a1 1 0 0 0-1 1v5a1 1 0 0 0 1 1Z"/><path d="M3 5a2 2 0 0 0 2 2h3"/><path d="M3 3v13a2 2 0 0 0 2 2h3"/>',
    drive: '<path d="M22 12H2"/><path d="M5.45 5.11 2 12v6a2 2 0 0 0 2 2h16a2 2 0 0 0 2-2v-6l-3.45-6.89A2 2 0 0 0 16.76 4H7.24a2 2 0 0 0-1.79 1.11z"/><path d="M6 16h.01M10 16h.01"/>',
    server: '<rect width="20" height="8" x="2" y="2" rx="2" ry="2"/><rect width="20" height="8" x="2" y="14" rx="2" ry="2"/><path d="M6 6h.01M6 18h.01"/>',
    monitor: '<rect width="20" height="14" x="2" y="3" rx="2"/><path d="M8 21h8"/><path d="M12 17v4"/>',
    laptop: '<path d="M20 16V7a2 2 0 0 0-2-2H6a2 2 0 0 0-2 2v9m16 0H4m16 0 1.28 2.55a1 1 0 0 1-.9 1.45H3.62a1 1 0 0 1-.9-1.45L4 16"/>',
    smartphone: '<rect width="14" height="20" x="5" y="2" rx="2" ry="2"/><path d="M12 18h.01"/>',
    wifi: '<path d="M12 20h.01"/><path d="M2 8.82a15 15 0 0 1 20 0"/><path d="M5 12.859a10 10 0 0 1 14 0"/><path d="M8.5 16.429a5 5 0 0 1 7 0"/>',
    globe: '<circle cx="12" cy="12" r="10"/><path d="M12 2a14.5 14.5 0 0 0 0 20 14.5 14.5 0 0 0 0-20"/><path d="M2 12h20"/>',
    qr: '<rect width="5" height="5" x="3" y="3" rx="1"/><rect width="5" height="5" x="16" y="3" rx="1"/><rect width="5" height="5" x="3" y="16" rx="1"/><path d="M21 16h-3a2 2 0 0 0-2 2v3"/><path d="M21 21v.01"/><path d="M12 7v3a2 2 0 0 1-2 2H7"/><path d="M3 12h.01"/><path d="M12 3h.01"/><path d="M12 16v.01"/><path d="M16 12h1"/><path d="M21 12v.01"/><path d="M12 21v-1"/>',
    building: '<rect width="16" height="20" x="4" y="2" rx="2"/><path d="M9 22v-4h6v4M8 6h.01M16 6h.01M12 6h.01M12 10h.01M12 14h.01M16 10h.01M16 14h.01M8 10h.01M8 14h.01"/>',
    tag: '<path d="M12.586 2.586A2 2 0 0 0 11.172 2H4a2 2 0 0 0-2 2v7.172a2 2 0 0 0 .586 1.414l8.704 8.704a2.426 2.426 0 0 0 3.42 0l6.58-6.58a2.426 2.426 0 0 0 0-3.42z"/><circle cx="7.5" cy="7.5" r=".5" fill="currentColor"/>',
    layers: '<path d="m12.83 2.18a2 2 0 0 0-1.66 0L2.6 6.08a1 1 0 0 0 0 1.83l8.58 3.91a2 2 0 0 0 1.66 0l8.58-3.9a1 1 0 0 0 0-1.83Z"/><path d="m22 17.65-9.17 4.16a2 2 0 0 1-1.66 0L2 17.65"/><path d="m22 12.65-9.17 4.16a2 2 0 0 1-1.66 0L2 12.65"/>',
    sparkle: '<path d="M9.937 15.5A2 2 0 0 0 8.5 14.063l-6.135-1.582a.5.5 0 0 1 0-.962L8.5 9.936A2 2 0 0 0 9.937 8.5l1.582-6.135a.5.5 0 0 1 .963 0L14.063 8.5A2 2 0 0 0 15.5 9.937l6.135 1.581a.5.5 0 0 1 0 .964L15.5 14.063a2 2 0 0 0-1.437 1.437l-1.582 6.135a.5.5 0 0 1-.963 0z"/>',
    inbox: '<polyline points="22 12 16 12 14 15 10 15 8 12 2 12"/><path d="M5.45 5.11 2 12v6a2 2 0 0 0 2 2h16a2 2 0 0 0 2-2v-6l-3.45-6.89A2 2 0 0 0 16.76 4H7.24a2 2 0 0 0-1.79 1.11z"/>',
    check: '<path d="M20 6 9 17l-5-5"/>',
    'circle-check': '<circle cx="12" cy="12" r="10"/><path d="m9 12 2 2 4-4"/>',
    x: '<path d="M18 6 6 18"/><path d="m6 6 12 12"/>',
    alert: '<path d="m21.73 18-8-14a2 2 0 0 0-3.48 0l-8 14A2 2 0 0 0 4 21h16a2 2 0 0 0 1.73-3"/><path d="M12 9v4"/><path d="M12 17h.01"/>',
    info: '<circle cx="12" cy="12" r="10"/><path d="M12 16v-4"/><path d="M12 8h.01"/>',
    refresh: '<path d="M3 12a9 9 0 0 1 9-9 9.75 9.75 0 0 1 6.74 2.74L21 8"/><path d="M21 3v5h-5"/><path d="M21 12a9 9 0 0 1-9 9 9.75 9.75 0 0 1-6.74-2.74L3 16"/><path d="M8 16H3v5"/>',
    play: '<polygon points="6 3 20 12 6 21 6 3"/>',
    pause: '<rect x="14" y="4" width="4" height="16" rx="1"/><rect x="6" y="4" width="4" height="16" rx="1"/>',
    'rewind-10': '<path d="M3 12a9 9 0 1 0 3-6.7L3 8"/><path d="M3 3v5h5"/><text x="12" y="15.2" text-anchor="middle" font-size="7.2" font-weight="700" fill="currentColor" stroke="none" font-family="system-ui,sans-serif">10</text>',
    'forward-10': '<path d="M21 12a9 9 0 1 1-3-6.7L21 8"/><path d="M21 3v5h-5"/><text x="12" y="15.2" text-anchor="middle" font-size="7.2" font-weight="700" fill="currentColor" stroke="none" font-family="system-ui,sans-serif">10</text>',
    volume: '<polygon points="11 5 6 9 2 9 2 15 6 15 11 19 11 5"/><path d="M15.54 8.46a5 5 0 0 1 0 7.07"/><path d="M19.07 4.93a10 10 0 0 1 0 14.14"/>',
    'volume-x': '<polygon points="11 5 6 9 2 9 2 15 6 15 11 19 11 5"/><line x1="22" x2="16" y1="9" y2="15"/><line x1="16" x2="22" y1="9" y2="15"/>',
    subtitles: '<rect width="18" height="14" x="3" y="5" rx="2"/><path d="M7 15h4M15 15h2M7 11h2M13 11h4"/>',
    sliders: '<line x1="21" x2="14" y1="4" y2="4"/><line x1="10" x2="3" y1="4" y2="4"/><line x1="21" x2="12" y1="12" y2="12"/><line x1="8" x2="3" y1="12" y2="12"/><line x1="21" x2="16" y1="20" y2="20"/><line x1="12" x2="3" y1="20" y2="20"/><line x1="14" x2="14" y1="2" y2="6"/><line x1="8" x2="8" y1="10" y2="14"/><line x1="16" x2="16" y1="18" y2="22"/>',
    maximize: '<path d="M8 3H5a2 2 0 0 0-2 2v3M21 8V5a2 2 0 0 0-2-2h-3M3 16v3a2 2 0 0 0 2 2h3M16 21h3a2 2 0 0 0 2-2v-3"/>',
    pip: '<path d="M21 9V6a2 2 0 0 0-2-2H4a2 2 0 0 0-2 2v10c0 1.1.9 2 2 2h4"/><rect width="10" height="7" x="12" y="13" rx="2"/>',
    rotate: '<path d="M21 12a9 9 0 1 1-9-9c2.52 0 4.93 1 6.74 2.74L21 8"/><path d="M21 3v5h-5"/>',
    external: '<path d="M15 3h6v6"/><path d="M10 14 21 3"/><path d="M18 13v6a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h6"/>',
    download: '<path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/><path d="m7 10 5 5 5-5"/><path d="M12 15V3"/>',
    upload: '<path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/><path d="m17 8-5-5-5 5"/><path d="M12 3v12"/>',
    'arrow-right': '<path d="M5 12h14"/><path d="m12 5 7 7-7 7"/>',
    'arrow-left': '<path d="m12 19-7-7 7-7"/><path d="M19 12H5"/>',
    'arrow-up': '<path d="m5 12 7-7 7 7"/><path d="M12 19V5"/>',
    'arrow-down': '<path d="M12 5v14"/><path d="m19 12-7 7-7-7"/>',
    'chevron-down': '<path d="m6 9 6 6 6-6"/>',
    'chevron-right': '<path d="m9 18 6-6-6-6"/>',
    grip: '<circle cx="9" cy="5" r="1"/><circle cx="9" cy="12" r="1"/><circle cx="9" cy="19" r="1"/><circle cx="15" cy="5" r="1"/><circle cx="15" cy="12" r="1"/><circle cx="15" cy="19" r="1"/>',
    more: '<circle cx="12" cy="12" r="1"/><circle cx="19" cy="12" r="1"/><circle cx="5" cy="12" r="1"/>',
    trash: '<path d="M3 6h18"/><path d="M19 6v14c0 1-1 2-2 2H7c-1 0-2-1-2-2V6"/><path d="M8 6V4c0-1 1-2 2-2h4c1 0 2 1 2 2v2"/>',
    archive: '<rect width="20" height="5" x="2" y="3" rx="1"/><path d="M4 8v11a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8"/><path d="M10 12h4"/>',
    undo: '<path d="M3 7v6h6"/><path d="M21 17a9 9 0 0 0-9-9 9 9 0 0 0-6 2.3L3 13"/>',
    pencil: '<path d="M21.174 6.812a1 1 0 0 0-3.986-3.987L3.842 16.174a2 2 0 0 0-.5.83l-1.321 4.352a.5.5 0 0 0 .623.622l4.353-1.32a2 2 0 0 0 .83-.497z"/>',
    log: '<path d="M15 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V7Z"/><path d="M14 2v4a2 2 0 0 0 2 2h4"/><path d="M10 9H8M16 13H8M16 17H8"/>',
    zap: '<path d="M4 14a1 1 0 0 1-.78-1.63l9.9-10.2a.5.5 0 0 1 .86.46l-1.92 6.02A1 1 0 0 0 13 10h7a1 1 0 0 1 .78 1.63l-9.9 10.2a.5.5 0 0 1-.86-.46l1.92-6.02A1 1 0 0 0 11 14z"/>',
    activity: '<path d="M22 12h-2.48a2 2 0 0 0-1.93 1.46l-2.35 8.36a.25.25 0 0 1-.48 0L9.24 2.18a.25.25 0 0 0-.48 0l-2.35 8.36A2 2 0 0 1 4.49 12H2"/>',
    bell: '<path d="M10.268 21a2 2 0 0 0 3.464 0"/><path d="M3.262 15.326A1 1 0 0 0 4 17h16a1 1 0 0 0 .74-1.673C19.41 13.956 18 12.499 18 8A6 6 0 0 0 6 8c0 4.499-1.411 5.956-2.738 7.326"/>',
    power: '<path d="M12 2v10"/><path d="M18.4 6.6a9 9 0 1 1-12.77.04"/>',
    window: '<rect x="2" y="4" width="20" height="16" rx="2"/><path d="M10 4v4M2 8h20M6 4v4"/>',
    dock: '<rect x="2" y="3" width="20" height="18" rx="2"/><path d="M2 15h20M7 18h.01M12 18h.01M17 18h.01"/>',
    language: '<path d="m5 8 6 6"/><path d="m4 14 6-6 2-3"/><path d="M2 5h12"/><path d="M7 2h1"/><path d="m22 22-5-10-5 10"/><path d="M14 18h6"/>',
    layout: '<rect width="18" height="18" x="3" y="3" rx="2"/><path d="M3 9h18"/>',
    contrast: '<circle cx="12" cy="12" r="9"/><path d="M12 3a9 9 0 0 1 0 18z" fill="currentColor"/>',
    database: '<ellipse cx="12" cy="5" rx="9" ry="3"/><path d="M3 5V19A9 3 0 0 0 21 19V5"/><path d="M3 12A9 3 0 0 0 21 12"/>',
    bookmark: '<path d="m19 21-7-4-7 4V5a2 2 0 0 1 2-2h10a2 2 0 0 1 2 2v16z"/>',
    'file-text': '<path d="M15 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V7Z"/><path d="M14 2v4a2 2 0 0 0 2 2h4"/><path d="M10 9H8M16 13H8M16 17H8"/>',
    merge: '<circle cx="18" cy="18" r="3"/><circle cx="6" cy="6" r="3"/><path d="M6 21V9a9 9 0 0 0 9 9"/>',
    switch: '<path d="m16 3 4 4-4 4"/><path d="M20 7H4"/><path d="m8 21-4-4 4-4"/><path d="M4 17h16"/>',
  };

  const icon = (n, size, extra) =>
    `<svg class="ic" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="${extra || 1.8}" stroke-linecap="round" stroke-linejoin="round"${size ? ` style="width:${size}px;height:${size}px"` : ''}>${I[n] || ''}</svg>`;

  // Unified crisp Momo peach silhouette: plump symmetrical peach with a classic
  // open curved crease and a twin-leaf sprout (unmistakably a peach — never
  // confused with macOS's single-leaf Apple menu icon — and sharp at 16–18px).
  const peachPaths =
    '<path fill-rule="evenodd" d="M12 8.9 C10.3 6.8 6.5 7.0 4.9 9.9 C3.3 12.8 4.4 16.7 7.6 19.3 C9.2 20.6 10.9 21.5 12 22.0 C13.1 21.5 14.8 20.6 16.4 19.3 C19.6 16.7 20.7 12.8 19.1 9.9 C17.5 7.0 13.7 6.8 12 8.9 Z M12.2 10.3 C13.7 11.4 14.3 13.1 13.8 15.0 C13.6 15.5 13.0 15.6 12.7 15.2 C12.5 14.9 12.5 14.6 12.6 14.2 C12.9 13.0 12.5 11.9 11.6 11.2 C11.3 10.9 11.4 10.3 11.8 10.2 C12.0 10.1 12.1 10.2 12.2 10.3 Z" fill="currentColor"/>' +
    '<path d="M12.5 5.9 C12.8 3.5 15.1 2.2 17.8 2.5 C17.3 4.9 15.2 6.2 12.5 5.9 Z" fill="currentColor"/>' +
    '<path d="M11.3 6.1 C9.1 6.3 7.3 5.2 6.9 3.3 C9.2 3.1 11.0 4.2 11.3 6.1 Z" fill="currentColor"/>';

  const markSVG = `<svg viewBox="0 0 24 24" fill="none">${peachPaths}</svg>`;
  const trayGlyph = (size) =>
    `<svg class="tray-glyph" viewBox="0 0 24 24" width="${size || 18}" height="${size || 18}" fill="none">${peachPaths}</svg>`;

  const winGlyph = {
    min: '<svg viewBox="0 0 10 10"><path d="M0 5.5h10" stroke="currentColor"/></svg>',
    max: '<svg viewBox="0 0 10 10"><rect x="0.5" y="0.5" width="9" height="9" rx="1.5" fill="none" stroke="currentColor"/></svg>',
    close: '<svg viewBox="0 0 10 10"><path d="M0.5 0.5l9 9M9.5 0.5l-9 9" stroke="currentColor"/></svg>',
  };
  const winButtons = (cls) =>
    `<div class="winbtns ${cls || ''}"><button class="winbtn" title="Minimize">${winGlyph.min}</button><button class="winbtn" title="Maximize">${winGlyph.max}</button><button class="winbtn close" title="Close">${winGlyph.close}</button></div>`;

  const withQuery = (href, over) => {
    const p = new URLSearchParams(location.search);
    for (const [k, v] of Object.entries(over || {})) v == null ? p.delete(k) : p.set(k, v);
    const s = p.toString();
    return href.split('?')[0] + (s ? '?' + s : '');
  };

  const here = location.pathname.split('/').pop() || 'index.html';
  const page = body.dataset.page || '';
  const themeIcon = theme === 'dark' ? 'moon' : 'sun';
  const nextTheme = theme === 'dark' ? 'light' : 'dark';
  const nextPrivacy = privacy ? null : '1';
  const thisMachine = os === 'mac' ? 'This Mac' : 'This PC';

  // Synthetic geometric poster palettes (never real covers).
  const palettes = [
    ['linear-gradient(155deg,#E6677B,#7B2D59)', '28%', '24%', '88px', '-18px', '42%'],
    ['linear-gradient(155deg,#4F79C8,#24396B)', '72%', '22%', '96px', '55%', '38%'],
    ['linear-gradient(155deg,#3AA58B,#1B5658)', '35%', '30%', '78px', '-12px', '50%'],
    ['linear-gradient(155deg,#D6834B,#7D372B)', '68%', '26%', '90px', '48%', '46%'],
    ['linear-gradient(155deg,#7D67C9,#3B2C74)', '24%', '28%', '84px', '-14px', '36%'],
    ['linear-gradient(155deg,#C85A8B,#5A2346)', '65%', '20%', '92px', '50%', '44%'],
    ['linear-gradient(155deg,#4C97B8,#1D4D69)', '30%', '22%', '86px', '-10px', '40%'],
    ['linear-gradient(155deg,#879B58,#3E522B)', '70%', '30%', '80px', '52%', '48%'],
    ['linear-gradient(155deg,#B86958,#5B282A)', '26%', '26%', '94px', '-20px', '44%'],
    ['linear-gradient(155deg,#5A758E,#263442)', '62%', '24%', '82px', '44%', '40%'],
  ];

  // Hydrate posters: data-p="CODE|STUDIO|paletteIdx|tag1,tag2|fav|progPct"
  document.querySelectorAll('.poster[data-p]').forEach(el => {
    const [code = '', studio = '', pi = '0', tags = '', fav = '', prog = ''] = el.dataset.p.split('|');
    const pal = palettes[Math.abs(parseInt(pi, 10) || 0) % palettes.length];
    el.style.setProperty('--g', pal[0]);
    el.style.setProperty('--x', pal[1]);
    el.style.setProperty('--y', pal[2]);
    let html = `<span class="shape" style="width:${pal[3]};height:${pal[3]};left:${pal[4]};top:${pal[5]}"></span>`;
    if (studio) html += `<span class="pm">${studio}</span>`;
    if (tags) {
      const ts = tags.split(',').filter(Boolean).map(t => `<span class="tag${t === 'AV1' ? ' av1' : ''}">${t}</span>`).join('');
      html += `<span class="tags">${ts}</span>`;
    }
    if (code) html += `<span class="pc">${code}</span>`;
    if (fav === 'fav') html += `<span class="fav">${icon('heart', 12)}</span>`;
    if (prog) html += `<span class="prog"><i style="width:${prog}%"></i></span>`;
    el.innerHTML = html + el.innerHTML;
  });

  // Navigation items (6 Manage entries kept directly visible per user decision;
  // Backup renamed to Sync; Nodes phrased naturally as Devices).
  const primary = [
    { id: 'home', label: 'Home', href: 'Home.html', mark: true },
    { id: 'library', label: 'Library', href: 'Library.html', ic: 'film', n: '1,486' },
    { id: 'catalog', label: 'Explore', href: 'Catalog.html', ic: 'compass' },
    { id: 'favorites', label: 'Favorites', href: 'Favorites.html', ic: 'heart', n: '128' },
    { id: 'history', label: 'History', href: 'History.html', ic: 'history' },
    { id: 'downloads', label: 'Downloads', href: 'Downloads.html', ic: 'download' },
  ];
  const manage = [
    { id: 'review', label: 'Review', href: 'Review.html', ic: 'inbox', badge: '4' },
    { id: 'organize', label: 'Organize', href: 'Organize.html', ic: 'folder-tree' },
    { id: 'fetch', label: 'Sources', href: 'Fetch.html', ic: 'globe' },
    { id: 'import', label: 'Import', href: 'Import.html', ic: 'folder' },
    { id: 'sync', label: 'Sync', href: 'Sync.html', ic: 'refresh' },
    { id: 'optimizer', label: 'AV1 Optimize', href: 'Optimizer.html', ic: 'zap', n: '1' },
  ];
  const devices = [
    { id: 'local', title: thisMachine, sub: '1,042 works', ic: os === 'mac' ? 'laptop' : 'monitor', dot: 'c-ok', href: 'Nodes.html' },
    { id: 'studio', title: 'Studio-PC', sub: 'Online · 2 ms', ic: 'monitor', dot: 'c-ok', href: 'Nodes.html' },
    { id: 'nas', title: 'LivingRoom-NAS', sub: 'Offline', ic: 'server', dot: 'c-hollow', href: 'Nodes.html' },
  ];

  function sidebar() {
    const pRows = primary.map(it => `
      <a class="sb-item${page === it.id ? ' active' : ''}" href="${withQuery(it.href)}">
        ${it.mark ? `<span class="mark" style="width:18px;height:18px;border-radius:5px">${markSVG}</span>` : icon(it.ic)}
        <span class="ellipsis">${it.label}</span>
        ${it.n ? `<span class="n">${it.n}</span>` : ''}
      </a>`).join('');
    const mRows = manage.map(it => `
      <a class="sb-item${page === it.id ? ' active' : ''}" href="${withQuery(it.href)}">
        ${icon(it.ic)}
        <span class="ellipsis">${it.label}</span>
        ${it.badge ? `<span class="badge">${it.badge}</span>` : (it.n ? `<span class="n">${it.n}</span>` : '')}
      </a>`).join('');
    const dRows = devices.map(d => `
      <a class="sb-row${page === 'nodes' && d.id === 'local' ? ' active' : ''}" href="${withQuery(d.href)}">
        <span class="tile">${icon(d.ic)}<i class="corner-dot ${d.dot}"></i></span>
        <span class="col grow"><span class="t ellipsis">${d.title}</span><span class="s ellipsis">${d.sub}</span></span>
      </a>`).join('');
    return `<nav class="sidebar" aria-label="Navigation">
      <div class="sb-top">
        <a class="icon-btn" title="Collapse sidebar" href="${withQuery(here, { nav: 'rail' })}">${icon('sidebar')}</a>
        <a class="icon-btn" title="Connect a device" href="${withQuery('NodesPair.html')}">${icon('plus')}</a>
        <span class="grow"></span>
        <a class="icon-btn${page === 'search' ? ' on' : ''}" title="${os === 'mac' ? 'Search (⌘K)' : 'Search (Ctrl+K)'}" href="${withQuery('Search.html')}">${icon('search')}</a>
      </div>
      ${pRows}
      <div class="sb-section"><span>Manage</span></div>
      ${mRows}
      <div class="sb-section"><a href="${withQuery('Nodes.html')}" style="color:inherit;text-decoration:none">Devices</a><span>2 online</span></div>
      ${dRows}
      <div class="sb-foot">
        <a class="icon-btn${page === 'tasks' ? ' on' : ''}" title="Tasks (3 active)" href="${withQuery('Tasks.html')}">${icon('activity')}<span class="count accent">3</span></a>
        <a class="icon-btn${privacy ? ' on' : ''}" title="${privacy ? 'Show covers & titles' : 'Blur covers & titles'}" href="${withQuery(here, { privacy: nextPrivacy })}">${icon(privacy ? 'eye-off' : 'eye')}</a>
        <a class="icon-btn" title="Switch appearance" href="${withQuery(here, { theme: nextTheme })}">${icon(themeIcon)}</a>
        <a class="icon-btn${page === 'settings' ? ' on' : ''}" title="Settings" href="${withQuery('Settings.html')}">${icon('gear')}</a>
        <a class="status-chip" href="${withQuery('Sync.html')}" title="Sync status"><span class="dot c-ok"></span><span>Synced</span></a>
      </div>
    </nav>`;
  }

  function rail() {
    const pBtns = primary.map(it => `
      <a class="rail-btn${page === it.id ? ' active' : ''}" title="${it.label}" href="${withQuery(it.href)}">
        ${it.mark ? `<span class="mark">${markSVG}</span>` : icon(it.ic)}
      </a>`).join('');
    const keyManage = [
      { id: 'review', label: 'Review (4)', href: 'Review.html', ic: 'inbox', badge: '4' },
      { id: 'organize', label: 'Organize', href: 'Organize.html', ic: 'folder-tree' },
      { id: 'fetch', label: 'Sources', href: 'Fetch.html', ic: 'globe' },
      { id: 'sync', label: 'Sync', href: 'Sync.html', ic: 'refresh' },
      { id: 'optimizer', label: 'AV1 Optimize', href: 'Optimizer.html', ic: 'zap' },
      { id: 'nodes', label: 'Devices (2 online)', href: 'Nodes.html', ic: 'server' },
    ];
    const mBtns = keyManage.map(it => `
      <a class="rail-btn${page === it.id ? ' active' : ''}" title="${it.label}" href="${withQuery(it.href)}">
        ${it.badge ? `<span class="icon-btn" style="pointer-events:none">${icon(it.ic)}<span class="count">${it.badge}</span></span>` : icon(it.ic)}
      </a>`).join('');
    return `<nav class="rail" aria-label="Navigation">
      <a class="rail-btn" title="Show sidebar" href="${withQuery(here, { nav: 'sidebar' })}">${icon('sidebar')}</a>
      <a class="rail-btn" title="Search" href="${withQuery('Search.html')}">${icon('search')}</a>
      <span class="rail-sep"></span>
      ${pBtns}
      <span class="rail-sep"></span>
      ${mBtns}
      <div class="rail-foot">
        <a class="rail-btn${page === 'tasks' ? ' active' : ''}" title="Tasks (3)" href="${withQuery('Tasks.html')}"><span class="icon-btn" style="pointer-events:none">${icon('activity')}<span class="count accent">3</span></span></a>
        <a class="rail-btn${privacy ? ' active' : ''}" title="Privacy blur" href="${withQuery(here, { privacy: nextPrivacy })}">${icon(privacy ? 'eye-off' : 'eye')}</a>
        <a class="rail-btn" title="Appearance" href="${withQuery(here, { theme: nextTheme })}">${icon(themeIcon)}</a>
        <a class="rail-btn${page === 'settings' ? ' active' : ''}" title="Settings" href="${withQuery('Settings.html')}">${icon('gear')}</a>
      </div>
    </nav>`;
  }

  function topbar() {
    const tabs = [
      { id: 'home', label: 'Home', href: 'Home.html', mark: true },
      { id: 'library', label: 'Library', href: 'Library.html', ic: 'film' },
      { id: 'catalog', label: 'Explore', href: 'Catalog.html', ic: 'compass' },
      { id: 'favorites', label: 'Favorites', href: 'Favorites.html', ic: 'heart' },
      { id: 'review', label: 'Review', href: 'Review.html', ic: 'inbox', badge: '4' },
      { id: 'organize', label: 'Organize', href: 'Organize.html', ic: 'folder-tree' },
      { id: 'sync', label: 'Sync', href: 'Sync.html', ic: 'refresh' },
      { id: 'nodes', label: 'Devices', href: 'Nodes.html', ic: 'server' },
    ];
    const pills = tabs.map(t => `
      <a class="tab-pill${page === t.id ? ' active' : ''}" href="${withQuery(t.href)}">
        ${t.mark ? `<span class="mark" style="width:16px;height:16px;border-radius:5px">${markSVG}</span>` : icon(t.ic, 14)}
        ${t.label}${t.badge ? `<span class="capsule warn" style="padding:0 5px;font-size:11px">${t.badge}</span>` : ''}
      </a>`).join('');
    return `<nav class="topbar" aria-label="Navigation">
      ${pills}
      <span class="drag"></span>
      <a class="icon-btn" title="Search" href="${withQuery('Search.html')}">${icon('search')}</a>
      <a class="icon-btn${page === 'downloads' ? ' on' : ''}" title="Downloads" href="${withQuery('Downloads.html')}">${icon('download')}</a>
      <a class="icon-btn${page === 'tasks' ? ' on' : ''}" title="Tasks" href="${withQuery('Tasks.html')}">${icon('activity')}<span class="count accent">3</span></a>
      <a class="icon-btn${privacy ? ' on' : ''}" title="Privacy blur" href="${withQuery(here, { privacy: nextPrivacy })}">${icon(privacy ? 'eye-off' : 'eye')}</a>
      <a class="icon-btn" title="Appearance" href="${withQuery(here, { theme: nextTheme })}">${icon(themeIcon)}</a>
      <a class="icon-btn${page === 'settings' ? ' on' : ''}" title="Settings" href="${withQuery('Settings.html')}">${icon('gear')}</a>
      ${os === 'win' ? '<span class="ph-sep"></span>' + winButtons() : '<span style="width:8px"></span>'}
    </nav>`;
  }

  // Hydrate inline icons (preserving custom class/style), brand marks, and tray glyphs.
  document.querySelectorAll('i[data-icon]').forEach(el => {
    const cls = el.className ? ' ' + el.className : '';
    const extraStyle = el.getAttribute('style') || '';
    const sizeStyle = el.dataset.size ? `width:${el.dataset.size}px;height:${el.dataset.size}px;` : '';
    const combinedStyle = sizeStyle + extraStyle;
    let svg = `<svg class="ic${cls}" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="${el.dataset.stroke || 1.8}" stroke-linecap="round" stroke-linejoin="round"${combinedStyle ? ` style="${combinedStyle}"` : ''}>${I[el.dataset.icon] || ''}</svg>`;
    el.outerHTML = svg;
  });
  document.querySelectorAll('.mark:empty').forEach(el => (el.innerHTML = markSVG));
  document.querySelectorAll('[data-tray-glyph]').forEach(el => {
    el.innerHTML = trayGlyph(el.dataset.trayGlyph || 18);
  });

  // Platform-specific wording (data-mac overrides Windows default).
  if (os === 'mac') {
    document.querySelectorAll('[data-mac]').forEach(el => (el.textContent = el.dataset.mac));
  }

  // Mount window chrome.
  const win = document.querySelector('.window');
  if (win) {
    if (shell === 'main') {
      const html = nav === 'rail' ? rail() : nav === 'tabs' ? topbar() : sidebar();
      win.insertAdjacentHTML('afterbegin', html);
    }
    if (os === 'mac' && shell !== 'none') {
      win.insertAdjacentHTML('afterbegin', '<div class="traffic"><span></span><span></span><span></span></div>');
    }
    if (os === 'win' && shell !== 'none' && nav !== 'tabs') {
      const header = win.querySelector('.pane-header');
      if (header) header.insertAdjacentHTML('beforeend', '<span class="ph-sep"></span>' + winButtons());
    }
    if (os === 'win' && (win.querySelector('.scrim') || win.querySelector('.lockwall'))) {
      win.querySelectorAll('.pane-header .winbtns').forEach(b => (b.style.visibility = 'hidden'));
      win.insertAdjacentHTML('beforeend', winButtons('overlay'));
    }
  }

  // First-run isometric computer modeling & composition matching Kyokai,
  // EasyTier MyGo, and Nextcloud MyGo (same author, AGPL-3.0-only):
  // exact viewX/viewY axonometric projection, rounded quarter-circle box,
  // front-left directional side lighting gradient, affine-projected OS logo,
  // layered ground shadow, green front LED, and 3/7 dashed flow lines.
  const art = document.querySelector('.setup-art');
  if (art) art.innerHTML = setupArt(+body.dataset.step || 1);
  function projectComputerSVG(isMac, cx, cy, idPrefix) {
    const viewX = [0.906, -0.423];
    const viewY = [-0.211, -0.453];
    const zoom = 1.25;
    const m = isMac
      ? { w: 110, d: 110, h: 34, r: 20, top: ['#FBFBFC', '#D2D2D6'], side: [230, 230, 234], edge: 'rgba(0,0,0,0.10)', logoColor: '#1D1D1F', logoSize: 30, led: [38, -19] }
      : { w: 150, d: 110, h: 12, r: 10, top: ['#6E6E72', '#3A3A3D'], side: [58, 58, 61], edge: 'rgba(255,255,255,0.18)', logoColor: 'rgba(18,18,20,0.55)', logoSize: 20, led: [55, -6] };
    const at = (x, y, z) => [(viewX[0] * x + viewX[1] * z) * zoom, (viewY[0] * x + viewY[1] * z - y) * zoom];
    const n = 6, hw = m.w / 2, hd = m.d / 2, r = m.r;
    const ring = [];
    for (const [kx, kz, start] of [[hw - r, hd - r, 0], [-(hw - r), hd - r, 90], [-(hw - r), -(hd - r), 180], [hw - r, -(hd - r), 270]]) {
      for (let i = 0; i <= n; i++) {
        const t = (start + 90 * i / n) * Math.PI / 180;
        ring.push([kx + r * Math.cos(t), kz + r * Math.sin(t)]);
      }
    }
    const topPts = ring.map(([x, z]) => at(x, 0, z));
    const botPts = ring.map(([x, z]) => at(x, -m.h, z));
    const lx = -0.35, lz = -0.94;
    let minX = Infinity, maxX = -Infinity;
    const quads = [], shades = [];
    for (let i = 0; i < ring.length; i++) {
      const p = ring[i], q = ring[(i + 1) % ring.length];
      const dx = q[0] - p[0], dz = q[1] - p[1];
      const len = Math.hypot(dx, dz);
      if (len < 0.01) continue;
      let nx = dz / len, nz = -dx / len;
      if (nx * (p[0] + q[0]) + nz * (p[1] + q[1]) < 0) { nx = -nx; nz = -nz; }
      if (viewY[0] * nx + viewY[1] * nz <= 0) continue;
      const quad = [at(p[0], 0, p[1]), at(q[0], 0, q[1]), at(q[0], -m.h, q[1]), at(p[0], -m.h, p[1])];
      quads.push(quad);
      const mid = (quad[0][0] + quad[1][0] + quad[2][0] + quad[3][0]) / 4;
      const k = 0.62 + 0.42 * Math.max(0, nx * lx + nz * lz);
      const sc = v => Math.min(255, Math.max(0, Math.round(v * k)));
      shades.push({ x: mid, c: `rgb(${sc(m.side[0])},${sc(m.side[1])},${sc(m.side[2])})` });
      for (const v of quad) { minX = Math.min(minX, v[0]); maxX = Math.max(maxX, v[0]); }
    }
    shades.sort((a, b) => a.x - b.x);
    const span = maxX - minX || 1;
    const stops = shades.map(s => `<stop offset="${((s.x - minX) / span * 100).toFixed(1)}%" stop-color="${s.c}"/>`).join('');
    let bx0 = Infinity, bx1 = -Infinity, by1 = -Infinity;
    for (const [vx, vy] of botPts) { bx0 = Math.min(bx0, vx); bx1 = Math.max(bx1, vx); by1 = Math.max(by1, vy); }
    const scx = cx + (bx0 + bx1) / 2, scy = cy + by1 + 3, srx = (bx1 - bx0) / 2;
    const fmt = v => v.toFixed(2);
    const polyStr = pts => 'M' + pts.map(([vx, vy]) => `${fmt(cx + vx)},${fmt(cy + vy)}`).join('L') + 'Z';
    const sidePath = quads.map(qd => polyStr(qd)).join('');
    const topPath = polyStr(topPts);
    // Affine map laying the OS logo flat on the top plane (top edge toward +z).
    const o = at(0, 0, 0), ux = at(10, 0, 0), dv = at(0, 0, -10);
    const ma = (ux[0] - o[0]) / 10, mb = (ux[1] - o[1]) / 10, mc = (dv[0] - o[0]) / 10, md = (dv[1] - o[1]) / 10;
    const ls = m.logoSize;
    const logoGlyph = isMac
      ? `<g transform="translate(${-ls / 2},${-ls / 2}) scale(${ls / 24})"><path fill="${m.logoColor}" d="M12.152 6.896c-.948 0-2.415-1.078-3.96-1.04-2.04.027-3.91 1.183-4.961 3.014-2.117 3.675-.546 9.103 1.519 12.09 1.013 1.454 2.208 3.09 3.792 3.039 1.52-.065 2.09-.987 3.935-.987 1.831 0 2.35.987 3.96.948 1.637-.026 2.676-1.48 3.676-2.948 1.156-1.688 1.636-3.325 1.662-3.415-.039-.013-3.182-1.221-3.22-4.857-.026-3.04 2.48-4.494 2.597-4.559-1.429-2.09-3.623-2.324-4.39-2.376-2-.156-3.675 1.09-4.61 1.09zM15.53 3.83c.843-1.012 1.4-2.427 1.245-3.83-1.207.052-2.662.805-3.532 1.818-.78.896-1.454 2.338-1.273 3.714 1.338.104 2.715-.688 3.559-1.701"/></g>`
      : `<g transform="translate(${-ls / 2},${-ls / 2}) scale(${ls / 4875})" fill="${m.logoColor}"><path d="M0 0h2311v2310H0zm2564 0h2311v2310H2564zM0 2564h2311v2311H0zm2564 0h2311v2311H2564"/></g>`;
    const led = at(m.led[0], m.led[1], -m.d / 2 - 0.3);
    return {
      defs: `<linearGradient id="${idPrefix}-side" x1="${fmt(cx + minX)}" y1="0" x2="${fmt(cx + maxX)}" y2="0" gradientUnits="userSpaceOnUse">${stops}</linearGradient>` +
            `<linearGradient id="${idPrefix}-top" x1="0" y1="0" x2="0" y2="1"><stop offset="0%" stop-color="${m.top[0]}"/><stop offset="100%" stop-color="${m.top[1]}"/></linearGradient>`,
      body: `<g class="bob">` +
            `<ellipse cx="${fmt(scx)}" cy="${fmt(scy)}" rx="${fmt(srx * 1.02)}" ry="${fmt(srx * 1.02 * 0.13)}" fill="rgba(0,0,0,0.16)"/>` +
            `<ellipse cx="${fmt(scx)}" cy="${fmt(scy)}" rx="${fmt(srx * 0.82)}" ry="${fmt(srx * 0.82 * 0.13)}" fill="rgba(0,0,0,0.18)"/>` +
            `<path d="${sidePath}" fill="url(#${idPrefix}-side)" stroke="url(#${idPrefix}-side)" stroke-width="0.6"/>` +
            `<path d="${topPath}" fill="url(#${idPrefix}-top)" stroke="${m.edge}" stroke-width="1"/>` +
            `<g transform="translate(${fmt(cx)},${fmt(cy)}) matrix(${fmt(ma)},${fmt(mb)},${fmt(mc)},${fmt(md)},0,0)">${logoGlyph}</g>` +
            `<circle cx="${fmt(cx + led[0])}" cy="${fmt(cy + led[1])}" r="2.4" fill="#34D399"/>` +
            `</g>`,
    };
  }
  function setupArt(step) {
    const cx = 160, cy = 350, mac = os === 'mac';
    const comp = projectComputerSVG(mac, cx, cy, 'mc');
    const peer = (x, y, ic, label, tone) =>
      `<g><circle cx="${x}" cy="${y}" r="22" fill="var(--pane)" stroke="var(--border)" stroke-width="1.5"/>` +
      `<g transform="translate(${x - 10},${y - 10}) scale(${20 / 24})" fill="none" stroke="${tone || 'var(--text)'}" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">${I[ic]}</g>` +
      (label ? `<text x="${x}" y="${y - 32}" text-anchor="middle" font-size="12" fill="var(--muted)">${label}</text>` : '') +
      `</g>`;
    const flow = (x0, y0, x1, y1, color) =>
      `<line x1="${x0}" y1="${y0}" x2="${x1}" y2="${y1}" stroke="${color || 'var(--accent)'}" stroke-width="2" stroke-dasharray="3 7" stroke-linecap="round" class="flow"/>`;
    const chip = (x, y, ic, text, ink) => {
      const cw = Math.max(88, Math.round(text.length * 5.8 + 42));
      return `<g transform="translate(${x},${y})"><rect x="${-cw / 2}" y="-13" width="${cw}" height="26" rx="13" fill="var(--pane)" stroke="var(--border)" stroke-width="1"/>` +
        `<g transform="translate(${-cw / 2 + 11},-7) scale(${14 / 24})" fill="none" stroke="${ink || 'var(--muted)'}" stroke-width="2.1" stroke-linecap="round" stroke-linejoin="round">${I[ic]}</g>` +
        `<text x="${-cw / 2 + 30}" y="4.2" font-size="12" font-weight="500" fill="var(--text)">${text}</text></g>`;
    };
    let scene = '';
    if (step === 1) {
      // Kyokai / EasyTier style: 3 clean source nodes above flowing into this computer.
      scene =
        flow(62, 192, cx - 22, cy - 30, 'var(--accent)') +
        flow(160, 146, cx, cy - 38, 'var(--accent)') +
        flow(258, 192, cx + 22, cy - 30, 'var(--accent)') +
        peer(62, 170, 'drive', 'Local drive') +
        `<g><rect x="132" y="96" width="56" height="56" rx="16" fill="url(#mg)"/>` +
        `<g transform="translate(142,106) scale(1.5)" color="#fff">${peachPaths}</g>` +
        `<text x="160" y="84" text-anchor="middle" font-size="12" font-weight="600" fill="var(--muted)">Momo MyGo</text></g>` +
        peer(258, 170, 'folder', 'NAS folder') +
        chip(cx, 258, 'lock', 'Private by default', 'var(--muted)');
    } else {
      scene =
        flow(60, 192, cx - 24, cy - 28, 'var(--brand)') +
        flow(160, 142, cx, cy - 38, 'var(--accent)') +
        flow(260, 192, cx + 24, cy - 28, 'var(--accent)') +
        peer(60, 170, 'download', 'Import', 'var(--brand)') +
        peer(160, 120, 'smartphone', 'Phone') +
        peer(260, 170, 'monitor', 'Other PC');
    }
    return `<svg viewBox="0 0 320 560" font-family="inherit"><defs>${comp.defs}<linearGradient id="mg" x1="0" y1="0" x2="1" y2="1"><stop offset="0%" stop-color="#FFB38A"/><stop offset="100%" stop-color="#F0627E"/></linearGradient></defs>${scene}${comp.body}<text x="${cx}" y="${cy + 114}" text-anchor="middle" font-size="13" font-weight="600" fill="var(--text)">${thisMachine}</text></svg>`;
  }

  // Lightweight interactive toggles for reviewing drafts in a browser.
  document.addEventListener('click', (e) => {
    const sw = e.target.closest('.switch');
    if (sw && !sw.dataset.static) sw.classList.toggle('on');

    const segItem = e.target.closest('.seg[data-interactive] > span, .seg[data-interactive] > button');
    if (segItem) {
      segItem.parentElement.querySelectorAll('.on').forEach(x => x.classList.remove('on'));
      segItem.classList.add('on');
      const target = segItem.dataset.show;
      if (target) {
        const grp = segItem.parentElement.dataset.interactive;
        document.querySelectorAll(`[data-panel-group="${grp}"]`).forEach(p => {
          p.classList.toggle('hidden', p.dataset.panel !== target);
        });
      }
    }

    const opt = e.target.closest('.option[data-opt-group]');
    if (opt) {
      const grp = opt.dataset.optGroup;
      document.querySelectorAll(`.option[data-opt-group="${grp}"]`).forEach(o => {
        const on = o === opt;
        o.classList.toggle('on', on);
        const r = o.querySelector('.radio');
        if (r) r.classList.toggle('on', on);
      });
      if (opt.dataset.show) {
        document.querySelectorAll(`[data-panel-group="${grp}"]`).forEach(p => {
          p.classList.toggle('hidden', p.dataset.panel !== opt.dataset.show);
        });
      }
    }
  });

  // Allow ?state=... and ?lang=... query params to activate preview states.
  const state = q.get('state');
  if (state) {
    document.querySelectorAll(`[data-show="${state}"]`).forEach(el => el.click());
  }
  const initLang = q.get('lang');
  if (initLang) {
    const target = document.querySelector(`[data-lang="${initLang}"]`);
    if (target) setTimeout(() => target.click(), 0);
  }

  // Preserve reviewer parameters across local HTML links.
  document.querySelectorAll('a[href$=".html"]').forEach(a => {
    if (!a.dataset.rawHref) a.href = withQuery(a.getAttribute('href'), { state: null });
  });

  // Reviewer bar (hidden with ?shot).
  const groups = [
    ['Overview', [
      ['index.html', '00 · Design index'],
    ]],
    ['Library & playback', [
      ['Home.html', '01 · Home'],
      ['Library.html', '02 · Library (Grid & scan)'],
      ['LibraryList.html', '03 · Library (List & bulk)'],
      ['WorkDetail.html', '04 · Work detail'],
      ['Catalog.html', '05 · Explore'],
      ['Favorites.html', '06 · Favorites'],
      ['History.html', '07 · History'],
      ['Search.html', '08 · Search (⌘K / Ctrl+K)'],
      ['Player.html', '09 · Player'],
    ]],
    ['Manage', [
      ['Review.html', '10 · Review'],
      ['Organize.html', '11 · Organize'],
      ['Fetch.html', '12 · Sources'],
      ['Import.html', '13 · Import'],
      ['Sync.html', '14 · Sync'],
      ['Optimizer.html', '15 · AV1 Optimize'],
      ['Tasks.html', '16 · Tasks'],
      ['Downloads.html', 'Downloads'],
      ['SettingsDownloads.html', 'Settings · Downloads'],
    ]],
    ['Devices & settings', [
      ['Nodes.html', '17 · Devices'],
      ['NodesPair.html', '18 · Connect device'],
      ['Settings.html', '19 · Settings · General'],
      ['SettingsPrivacy.html', '20 · Settings · Privacy & updates'],
      ['AppLock.html', '21 · App lock'],
      ['SetupWelcome.html', '22 · Setup · Library'],
      ['SetupMore.html', '23 · Setup · Optional'],
      ['Tray.html', '24 · Menu bar & tray'],
    ]],
    ['Mobile', [
      ['Mobile.html', '25 · Android phone & foldable'],
    ]],
  ];

  const optionsHTML = groups.map(([g, items]) =>
    `<optgroup label="${g}">${items.map(([f, l]) => `<option value="${withQuery(f, { state: null })}"${f === here ? ' selected' : ''}>${l}</option>`).join('')}</optgroup>`
  ).join('');
  const seg = (key, cur, opts) =>
    `<span class="rs">${opts.map(([v, l]) => `<a class="${cur === v ? 'on' : ''}" href="${withQuery(here, { [key]: v })}">${l}</a>`).join('')}</span>`;

  const bar = document.createElement('div');
  bar.className = 'review-bar';
  const showOS = !body.dataset.hideOs;
  bar.innerHTML = `<a href="${withQuery('index.html', { state: null })}" style="display:inline-flex;align-items:center;gap:6px"><span class="mark" style="width:16px;height:16px;border-radius:4px">${markSVG}</span><span>Momo MyGo</span></a>
    <select aria-label="Screen" onchange="location.href=this.value">${optionsHTML}</select>
    ${showOS ? seg('os', os, [['win', 'Win'], ['mac', 'Mac']]) : ''}
    ${seg('theme', theme, [['light', 'Light'], ['dark', 'Dark']])}
    ${shell === 'main' ? seg('nav', nav, [['sidebar', 'Sidebar'], ['rail', 'Rail'], ['tabs', 'Tabs']]) : ''}
    ${seg('accent', accent, [['blue', 'Blue'], ['peach', 'Peach']])}
    ${seg('privacy', privacy ? '1' : '0', [['0', 'Normal'], ['1', 'Blur']])}`;
  if (!q.has('shot')) body.appendChild(bar);
})();
