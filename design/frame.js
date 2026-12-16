/* Shared frame for the Momo MyGo interface drafts: draws the window's chrome
   (sidebar, rail or top tabs; Windows buttons or macOS traffic lights), Lucide
   line icons, synthetic geometric poster placeholders, per-system wording,
   first-run isometric illustrations, and a reviewer bar.
   Query: ?os=win|mac&theme=light|dark&nav=sidebar|rail|tabs&accent=blue|peach&privacy=0|1 */
(function () {
  const q = new URLSearchParams(location.search);
  const body = document.body;
  const os = body.dataset.osForce || q.get('os') || body.dataset.os || 'win';
  const theme = q.get('theme') || 'light';
  const accent = q.get('accent') || 'blue';
  const privacy = q.get('privacy') === '1' || body.dataset.privacyForce === '1';
  const shell = body.dataset.shell || 'main'; // main | setup | none
  const nav = shell === 'main' ? (q.get('nav') || body.dataset.nav || 'sidebar') : shell;
  const root = document.documentElement;
  root.classList.add('os-' + os, 'theme-' + theme, 'nav-' + nav);
  if (accent === 'peach') root.classList.add('accent-peach');
  if (privacy) root.classList.add('privacy');

  // Lucide line icons (ISC), 24x24 viewBox.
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
    'shield-alert': '<path d="M20 13c0 5-3.5 7.5-7.66 8.95a1 1 0 0 1-.67-.01C7.5 20.5 4 18 4 13V6a1 1 0 0 1 1-1c2 0 4.5-1.2 6.24-2.72a1.17 1.17 0 0 1 1.52 0C14.51 3.81 17 5 19 5a1 1 0 0 1 1 1z"/><path d="M12 8v4"/><path d="M12 16h.01"/>',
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
    link: '<path d="M10 13a5 5 0 0 0 7.54.54l3-3a5 5 0 0 0-7.07-7.07l-1.72 1.71"/><path d="M14 11a5 5 0 0 0-7.54-.54l-3 3a5 5 0 0 0 7.07 7.07l1.71-1.71"/>',
    qr: '<rect width="5" height="5" x="3" y="3" rx="1"/><rect width="5" height="5" x="16" y="3" rx="1"/><rect width="5" height="5" x="3" y="16" rx="1"/><path d="M21 16h-3a2 2 0 0 0-2 2v3"/><path d="M21 21v.01"/><path d="M12 7v3a2 2 0 0 1-2 2H7"/><path d="M3 12h.01"/><path d="M12 3h.01"/><path d="M12 16v.01"/><path d="M16 12h1"/><path d="M21 12v.01"/><path d="M12 21v-1"/>',
    users: '<path d="M16 21v-2a4 4 0 0 0-4-4H6a4 4 0 0 0-4 4v2"/><circle cx="9" cy="7" r="4"/><path d="M22 21v-2a4 4 0 0 0-3-3.87"/><path d="M16 3.13a4 4 0 0 1 0 7.75"/>',
    user: '<path d="M19 21v-2a4 4 0 0 0-4-4H9a4 4 0 0 0-4 4v2"/><circle cx="12" cy="7" r="4"/>',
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
    'skip-back': '<polygon points="19 20 9 12 19 4 19 20"/><line x1="5" x2="5" y1="19" y2="5"/>',
    'skip-fwd': '<polygon points="5 4 15 12 5 20 5 4"/><line x1="19" x2="19" y1="5" y2="19"/>',
    volume: '<polygon points="11 5 6 9 2 9 2 15 6 15 11 19 11 5"/><path d="M15.54 8.46a5 5 0 0 1 0 7.07"/><path d="M19.07 4.93a10 10 0 0 1 0 14.14"/>',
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
    'chevron-down': '<path d="m6 9 6 6 6-6"/>',
    'chevron-right': '<path d="m9 18 6-6-6-6"/>',
    more: '<circle cx="12" cy="12" r="1"/><circle cx="19" cy="12" r="1"/><circle cx="5" cy="12" r="1"/>',
    trash: '<path d="M3 6h18"/><path d="M19 6v14c0 1-1 2-2 2H7c-1 0-2-1-2-2V6"/><path d="M8 6V4c0-1 1-2 2-2h4c1 0 2 1 2 2v2"/>',
    archive: '<rect width="20" height="5" x="2" y="3" rx="1"/><path d="M4 8v11a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8"/><path d="M10 12h4"/>',
    undo: '<path d="M3 7v6h6"/><path d="M21 17a9 9 0 0 0-9-9 9 9 0 0 0-6 2.3L3 13"/>',
    copy: '<rect width="14" height="14" x="8" y="8" rx="2"/><path d="M4 16c-1.1 0-2-.9-2-2V4c0-1.1.9-2 2-2h10c1.1 0 2 .9 2 2"/>',
    pencil: '<path d="M21.174 6.812a1 1 0 0 0-3.986-3.987L3.842 16.174a2 2 0 0 0-.5.83l-1.321 4.352a.5.5 0 0 0 .623.622l4.353-1.32a2 2 0 0 0 .83-.497z"/>',
    log: '<path d="M15 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V7Z"/><path d="M14 2v4a2 2 0 0 0 2 2h4"/><path d="M10 9H8M16 13H8M16 17H8"/>',
    cpu: '<rect width="16" height="16" x="4" y="4" rx="2"/><rect width="6" height="6" x="9" y="9" rx="1"/><path d="M15 2v2M15 20v2M2 15h2M2 9h2M20 15h2M20 9h2M9 2v2M9 20v2"/>',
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
    cloud: '<path d="M17.5 19H9a7 7 0 1 1 6.71-9h1.79a4.5 4.5 0 1 1 0 9Z"/>',
    'cloud-off': '<path d="m2 2 20 20"/><path d="M5.782 5.782A7 7 0 0 0 9 19h8.5a4.5 4.5 0 0 0 1.307-.193"/><path d="M21.532 16.5A4.5 4.5 0 0 0 17.5 10h-1.79A7.008 7.008 0 0 0 10 5.07"/>',
    filter: '<polygon points="22 3 2 3 10 12.46 10 19 14 21 14 12.46 22 3"/>',
    bookmark: '<path d="m19 21-7-4-7 4V5a2 2 0 0 1 2-2h10a2 2 0 0 1 2 2v16z"/>',
    'file-video': '<path d="M15 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V7Z"/><path d="M14 2v4a2 2 0 0 0 2 2h4"/><path d="m10 11 5 3-5 3v-6Z"/>',
    'file-text': '<path d="M15 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V7Z"/><path d="M14 2v4a2 2 0 0 0 2 2h4"/><path d="M10 9H8M16 13H8M16 17H8"/>',
    merge: '<circle cx="18" cy="18" r="3"/><circle cx="6" cy="6" r="3"/><path d="M6 21V9a9 9 0 0 0 9 9"/>',
    switch: '<path d="m16 3 4 4-4 4"/><path d="M20 7H4"/><path d="m8 21-4-4 4-4"/><path d="M4 17h16"/>',
  };

  const icon = (n, size, extra) =>
    `<svg class="ic" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="${extra || 1.8}" stroke-linecap="round" stroke-linejoin="round"${size ? ` style="width:${size}px;height:${size}px"` : ''}>${I[n] || ''}</svg>`;

  // Momo peach mark: clean geometric peach silhouette with subtle leaf accent.
  const markSVG = '<svg viewBox="0 0 24 24" fill="none"><path d="M12 6.5c-2.6-1.9-6.6-.4-6.8 3.6-.2 3.8 2.9 7.1 6.8 9.2 3.9-2.1 7-5.4 6.8-9.2-.2-4-4.2-5.5-6.8-3.6Z" fill="#fff" opacity=".95"/><path d="M12.2 6.4c.5-2 2.1-3.1 4-3-.3 1.8-1.6 3-3.6 3.1" stroke="#fff" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"/></svg>';

  const winGlyph = {
    min: '<svg viewBox="0 0 10 10"><path d="M0 5.5h10" stroke="currentColor"/></svg>',
    max: '<svg viewBox="0 0 10 10"><rect x="0.5" y="0.5" width="9" height="9" rx="1.5" fill="none" stroke="currentColor"/></svg>',
    close: '<svg viewBox="0 0 10 10"><path d="M0.5 0.5l9 9M9.5 0.5l-9 9" stroke="currentColor"/></svg>',
  };
  const winButtons = (cls) =>
    `<div class="winbtns ${cls || ''}"><button class="winbtn" title="Minimize">${winGlyph.min}</button><button class="winbtn" title="Maximize">${winGlyph.max}</button><button class="winbtn close" title="Close">${winGlyph.close}</button></div>`;

  // Preserve reviewer selections across all links.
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

  // Synthetic poster palettes (abstract gradients only — never real covers).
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

  // Hydrate declarative synthetic posters: data-p="CODE|STUDIO|paletteIdx|tag1,tag2|fav|progPct"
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
    if (fav === 'fav') html += `<span class="fav">${icon('heart', 13)}</span>`;
    if (prog) html += `<span class="prog"><i style="width:${prog}%"></i></span>`;
    el.innerHTML = html + el.innerHTML;
  });

  // Navigation items.
  const primary = [
    { id: 'home', label: 'Home', href: 'Home.html', mark: true },
    { id: 'library', label: 'Library', href: 'Library.html', ic: 'film', n: '1,486' },
    { id: 'catalog', label: 'Explore', href: 'Catalog.html', ic: 'compass' },
    { id: 'favorites', label: 'Favorites', href: 'Favorites.html', ic: 'heart', n: '128' },
    { id: 'history', label: 'History', href: 'History.html', ic: 'history' },
  ];
  const manage = [
    { id: 'review', label: 'Review', href: 'Review.html', ic: 'inbox', badge: '4' },
    { id: 'organize', label: 'Organize', href: 'Organize.html', ic: 'folder-tree' },
    { id: 'fetch', label: 'Sources', href: 'Fetch.html', ic: 'globe' },
    { id: 'import', label: 'Import', href: 'Import.html', ic: 'download' },
    { id: 'backup', label: 'Backup', href: 'Backup.html', ic: 'archive' },
    { id: 'optimizer', label: 'AV1 Optimize', href: 'Optimizer.html', ic: 'zap', n: '1' },
  ];
  const nodes = [
    { id: 'local', title: thisMachine, sub: 'Local · 1,042 works', ic: os === 'mac' ? 'laptop' : 'monitor', dot: 'c-ok', href: 'Nodes.html' },
    { id: 'studio', title: 'Studio-PC', sub: 'LAN · 2 ms · 718 works', ic: 'monitor', dot: 'c-sync', href: 'Nodes.html' },
    { id: 'nas', title: 'LivingRoom-NAS', sub: 'Offline · cached index', ic: 'server', dot: 'c-hollow', href: 'Nodes.html' },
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
    const nRows = nodes.map(n => `
      <a class="sb-row${page === 'nodes' && n.id === 'local' ? ' active' : ''}" style="height:42px" href="${withQuery(n.href)}">
        <span class="tile">${icon(n.ic)}<i class="corner-dot ${n.dot}"></i></span>
        <span class="col grow"><span class="t ellipsis" style="font-size:13px">${n.title}</span><span class="s ellipsis">${n.sub}</span></span>
      </a>`).join('');
    return `<nav class="sidebar" aria-label="Navigation">
      <div class="sb-top">
        <a class="icon-btn" title="Hide the sidebar" href="${withQuery(here, { nav: 'rail' })}">${icon('sidebar')}</a>
        <a class="icon-btn" title="Pair a PC or import" href="${withQuery('NodesPair.html')}">${icon('plus')}</a>
        <span class="grow"></span>
        <a class="icon-btn${page === 'search' ? ' on' : ''}" title="${os === 'mac' ? 'Search (⌘K)' : 'Search (Ctrl+K)'}" href="${withQuery('Search.html')}">${icon('search')}</a>
      </div>
      ${pRows}
      <div class="sb-section"><span>Manage</span></div>
      ${mRows}
      <div class="sb-section"><a href="${withQuery('Nodes.html')}" style="color:inherit;text-decoration:none">Nodes</a><span>2 online</span></div>
      ${nRows}
      <div class="sb-foot">
        <a class="icon-btn${page === 'tasks' ? ' on' : ''}" title="Task center" href="${withQuery('Tasks.html')}">${icon('activity')}<span class="count accent">3</span></a>
        <a class="icon-btn${privacy ? ' on' : ''}" title="${privacy ? 'Show covers & titles' : 'Blur covers & titles (Privacy)'}" href="${withQuery(here, { privacy: nextPrivacy })}">${icon(privacy ? 'eye-off' : 'eye')}</a>
        <a class="icon-btn" title="Appearance" href="${withQuery(here, { theme: nextTheme })}">${icon(themeIcon)}</a>
        <a class="icon-btn${page === 'settings' ? ' on' : ''}" title="Settings" href="${withQuery('Settings.html')}">${icon('gear')}</a>
        <a class="status-chip" style="color:var(--muted);text-decoration:none" href="${withQuery('Nodes.html')}" title="Node status"><span class="dot c-ok"></span><span>2 online</span></a>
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
      { id: 'backup', label: 'Backup', href: 'Backup.html', ic: 'archive' },
      { id: 'optimizer', label: 'AV1 Optimize', href: 'Optimizer.html', ic: 'zap' },
      { id: 'nodes', label: 'Nodes (2 online)', href: 'Nodes.html', ic: 'server' },
    ];
    const mBtns = keyManage.map(it => `
      <a class="rail-btn${page === it.id ? ' active' : ''}" title="${it.label}" href="${withQuery(it.href)}">
        ${it.badge ? `<span class="icon-btn" style="pointer-events:none">${icon(it.ic)}<span class="count">${it.badge}</span></span>` : icon(it.ic)}
      </a>`).join('');
    return `<nav class="rail" aria-label="Navigation">
      <a class="rail-btn" title="Show the sidebar" href="${withQuery(here, { nav: 'sidebar' })}">${icon('sidebar')}</a>
      <a class="rail-btn" title="Search" href="${withQuery('Search.html')}">${icon('search')}</a>
      <span class="rail-sep"></span>
      ${pBtns}
      <span class="rail-sep"></span>
      ${mBtns}
      <div class="rail-foot">
        <a class="rail-btn${page === 'tasks' ? ' active' : ''}" title="Task center (3)" href="${withQuery('Tasks.html')}"><span class="icon-btn" style="pointer-events:none">${icon('activity')}<span class="count accent">3</span></span></a>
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
      { id: 'nodes', label: 'Nodes', href: 'Nodes.html', ic: 'server' },
      { id: 'optimizer', label: 'AV1', href: 'Optimizer.html', ic: 'zap' },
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
      <a class="icon-btn${page === 'tasks' ? ' on' : ''}" title="Task center" href="${withQuery('Tasks.html')}">${icon('activity')}<span class="count accent">3</span></a>
      <a class="icon-btn${privacy ? ' on' : ''}" title="Privacy blur" href="${withQuery(here, { privacy: nextPrivacy })}">${icon(privacy ? 'eye-off' : 'eye')}</a>
      <a class="icon-btn" title="Appearance" href="${withQuery(here, { theme: nextTheme })}">${icon(themeIcon)}</a>
      <a class="icon-btn${page === 'settings' ? ' on' : ''}" title="Settings" href="${withQuery('Settings.html')}">${icon('gear')}</a>
      <a class="status-chip" style="margin-right:4px;color:var(--muted);text-decoration:none" href="${withQuery('Nodes.html')}"><span class="dot c-ok"></span><span>2 online</span></a>
      ${os === 'win' ? '<span class="ph-sep"></span>' + winButtons() : '<span style="width:8px"></span>'}
    </nav>`;
  }

  // Hydrate inline icons and marks.
  document.querySelectorAll('i[data-icon]').forEach(el => {
    const cls = el.className ? ' ' + el.className : '';
    const svg = icon(el.dataset.icon, el.dataset.size, el.dataset.stroke);
    el.outerHTML = cls ? svg.replace('class="ic"', `class="ic${cls}"`) : svg;
  });
  document.querySelectorAll('.mark:empty').forEach(el => (el.innerHTML = markSVG));

  // Platform-specific wording (data-mac overrides Windows default).
  if (os === 'mac') {
    document.querySelectorAll('[data-mac]').forEach(el => (el.textContent = el.dataset.mac));
  }

  // Mount chrome inside .window.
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

  // First-run isometric SVG illustrations.
  const art = document.querySelector('.setup-art');
  if (art) art.innerHTML = setupArt(+body.dataset.step || 1);
  function setupArt(step) {
    const cx = 170, mac = os === 'mac';
    const w = mac ? 84 : 108, h = mac ? 34 : 42, t = mac ? 30 : 16, y0 = 398;
    const top = `${cx},${y0} ${cx + w},${y0 + h} ${cx},${y0 + 2 * h} ${cx - w},${y0 + h}`;
    const left = `${cx - w},${y0 + h} ${cx},${y0 + 2 * h} ${cx},${y0 + 2 * h + t} ${cx - w},${y0 + h + t}`;
    const right = `${cx},${y0 + 2 * h} ${cx + w},${y0 + h} ${cx + w},${y0 + h + t} ${cx},${y0 + 2 * h + t}`;
    const R = 60, M = `matrix(${w / 2 / R},${h / 2 / R},${-w / 2 / R},${h / 2 / R},${cx},${y0 + h})`;
    const c = mac ? { top: '#E4E4E7', l: '#C9C9CE', r: '#B4B4BA', logo: '#9A9AA2' } : { top: '#3F3F46', l: '#27272A', r: '#1F1F23', logo: '#D4D4D8' };
    const logo = mac
      ? `<g transform="${M}"><path transform="translate(-15,-16) scale(1.25)" fill="${c.logo}" d="M16.4 12.6c0-2.6 2.1-3.8 2.2-3.9-1.2-1.8-3.1-2-3.7-2-1.6-.2-3.1.9-3.9.9-.8 0-2-.9-3.4-.9-1.7 0-3.3 1-4.2 2.6-1.8 3.1-.5 7.7 1.3 10.2.9 1.2 1.9 2.6 3.2 2.6 1.3-.1 1.8-.8 3.3-.8 1.6 0 2 .8 3.4.8 1.4 0 2.3-1.3 3.1-2.5 1-1.4 1.4-2.8 1.4-2.9 0 0-2.7-1-2.7-4.1zM13.9 5c.7-.9 1.2-2 1-3.2-1 0-2.3.7-3 1.6-.7.8-1.3 2-1.1 3.1 1.2.1 2.3-.6 3.1-1.5z"/></g>`
      : `<g transform="${M}" fill="${c.logo}"><rect x="-13" y="-13" width="12" height="12"/><rect x="1" y="-13" width="12" height="12"/><rect x="-13" y="1" width="12" height="12"/><rect x="1" y="1" width="12" height="12"/></g>`;
    const led = mac ? '' : `<circle cx="${cx + w - 22}" cy="${y0 + h + 8}" r="2.2" fill="#22C55E"/>`;
    const computer = `<ellipse cx="${cx}" cy="${y0 + 2 * h + t + 10}" rx="${w + 8}" ry="14" fill="#000" opacity=".10"/>
      <polygon points="${left}" fill="${c.l}"/><polygon points="${right}" fill="${c.r}"/><polygon points="${top}" fill="${c.top}" stroke="rgba(255,255,255,.15)"/>${logo}${led}
      <text x="${cx}" y="${y0 + 2 * h + t + 44}" text-anchor="middle" font-size="13" font-weight="600" fill="var(--text)">${thisMachine}</text>`;
    const badge = (x, y, ic, text, tone) => {
      const tw = text.length * 5.9 + 12;
      return `<g transform="translate(${x},${y})"><rect x="${-(tw + 28) / 2}" y="-14" width="${tw + 28}" height="28" rx="14" fill="var(--pane)" stroke="var(--border)"/>
        <g transform="translate(${-(tw + 28) / 2 + 10},-7) scale(.58)" fill="none" stroke="${tone || 'var(--muted)'}" stroke-width="2.3" stroke-linecap="round" stroke-linejoin="round">${I[ic]}</g>
        <text x="${-(tw + 28) / 2 + 28}" y="4.5" font-size="12" fill="var(--text)">${text}</text></g>`;
    };
    const flow = (d, color, solid) => `<path d="${d}" fill="none" stroke="${color || 'var(--accent)'}" stroke-width="2" ${solid ? '' : 'stroke-dasharray="5 6" class="flow"'}/>`;
    let topBlock = '', mid = '';
    if (step === 1) {
      topBlock = `<rect x="108" y="48" width="124" height="92" rx="22" fill="var(--pane)" stroke="var(--border)"/>
        <defs><linearGradient id="mg" x1="0" y1="0" x2="1" y2="1"><stop offset="0%" stop-color="#FFB38A"/><stop offset="100%" stop-color="#F0627E"/></linearGradient></defs>
        <rect x="142" y="66" width="56" height="56" rx="16" fill="url(#mg)"/>
        <g transform="translate(152,76) scale(1.5)">${markSVG.replace('<svg viewBox="0 0 24 24" fill="none">', '').replace('</svg>', '')}</g>
        <text x="170" y="160" text-anchor="middle" font-size="12" fill="var(--muted)">Local-first node</text>`;
      mid = flow(`M${cx - 34},${y0 + 6} C 46,320 56,245 124,142`) +
        flow(`M${cx + 34},${y0 + 6} C 294,320 284,245 216,142`, 'var(--success)') +
        `<g class="drift">${badge(84, 260, 'drive', 'Local disk', 'var(--accent)')}</g>` +
        `<g class="drift d2">${badge(256, 260, 'folder', 'NAS mount', 'var(--success)')}</g>` +
        badge(170, 336, 'shield-check', 'Remote access off', 'var(--muted)');
    } else {
      topBlock = `<rect x="44" y="54" width="112" height="78" rx="16" fill="var(--pane)" stroke="var(--border)"/>
        <g transform="translate(86,68) scale(1.1)" fill="none" stroke="var(--brand)" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">${I.download}</g>
        <text x="100" y="114" text-anchor="middle" font-size="11.5" font-weight="600" fill="var(--text)">Peach · Jellyfin</text>
        <rect x="184" y="54" width="112" height="78" rx="16" fill="var(--pane)" stroke="var(--border)"/>
        <g transform="translate(226,68) scale(1.1)" fill="none" stroke="var(--accent)" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">${I.monitor}</g>
        <text x="240" y="114" text-anchor="middle" font-size="11.5" font-weight="600" fill="var(--text)">Another PC</text>`;
      mid = flow(`M100,132 C 100,240 144,300 ${cx - 18},${y0}`, 'var(--brand)') +
        flow(`M240,132 C 240,240 196,300 ${cx + 18},${y0}`, 'var(--accent)') +
        badge(98, 232, 'shield-check', 'Read-only import', 'var(--brand)') +
        badge(240, 294, 'lock', 'Paired & encrypted', 'var(--accent)');
    }
    return `<svg viewBox="0 0 340 560" font-family="inherit">${mid}${topBlock}${computer}</svg>`;
  }

  // Keep reviewer parameters on every local HTML link.
  document.querySelectorAll('a[href$=".html"]').forEach(a => {
    if (!a.dataset.rawHref) a.href = withQuery(a.getAttribute('href'));
  });

  // Reviewer bar (hidden with ?shot).
  const groups = [
    ['Overview', [
      ['index.html', '00 · Design index'],
    ]],
    ['Core library (v0.1.0)', [
      ['Home.html', '01 · Home'],
      ['Library.html', '02 · Global library (Grid)'],
      ['LibraryList.html', '03 · Library (List & bulk)'],
      ['WorkDetail.html', '04 · Work detail & sources'],
      ['Catalog.html', '05 · Studios, people & tags'],
      ['Favorites.html', '06 · Favorites & collections'],
      ['History.html', '07 · Watch history'],
      ['Search.html', '08 · Global search (Ctrl+K)'],
      ['Player.html', '09 · Built-in player'],
    ]],
    ['Metadata, organize & import', [
      ['Review.html', '10 · Review & conflicts'],
      ['Fetch.html', '11 · Fetch & source matrix'],
      ['Organize.html', '12 · Organizer & Dry Run'],
      ['Import.html', '13 · Peach & Jellyfin import'],
    ]],
    ['Nodes, backup & AV1', [
      ['Nodes.html', '14 · Nodes & permissions'],
      ['NodesPair.html', '15 · Pair a node'],
      ['Backup.html', '16 · Backup & user sync'],
      ['Optimizer.html', '17 · AV1 optimizer'],
      ['Tasks.html', '18 · Task center'],
    ]],
    ['Settings, privacy & system', [
      ['Settings.html', '19 · Settings · General'],
      ['SettingsPrivacy.html', '20 · Settings · Privacy & updates'],
      ['AppLock.html', '21 · App lock & PIN'],
      ['SetupWelcome.html', '22 · Setup 1 · Local library'],
      ['SetupMore.html', '23 · Setup 2 · Import & pair'],
      ['Tray.html', '24 · Tray & menu bar'],
    ]],
    ['Mobile (v0.2.0)', [
      ['Mobile.html', '25 · Android phone & foldable'],
    ]],
  ];

  const optionsHTML = groups.map(([g, items]) =>
    `<optgroup label="${g}">${items.map(([f, l]) => `<option value="${withQuery(f)}"${f === here ? ' selected' : ''}>${l}</option>`).join('')}</optgroup>`
  ).join('');
  const seg = (key, cur, opts) =>
    `<span class="rs">${opts.map(([v, l]) => `<a class="${cur === v ? 'on' : ''}" href="${withQuery(here, { [key]: v })}">${l}</a>`).join('')}</span>`;

  const bar = document.createElement('div');
  bar.className = 'review-bar';
  const showOS = !body.dataset.hideOs;
  bar.innerHTML = `<a href="${withQuery('index.html')}" style="display:inline-flex;align-items:center;gap:6px"><span class="mark" style="width:16px;height:16px;border-radius:4px">${markSVG}</span><span>Momo MyGo</span></a>
    <select aria-label="Screen" onchange="location.href=this.value">${optionsHTML}</select>
    ${showOS ? seg('os', os, [['win', 'Win'], ['mac', 'Mac']]) : ''}
    ${seg('theme', theme, [['light', 'Light'], ['dark', 'Dark']])}
    ${shell === 'main' ? seg('nav', nav, [['sidebar', 'Sidebar'], ['rail', 'Rail'], ['tabs', 'Tabs']]) : ''}
    ${seg('accent', accent, [['blue', 'Blue'], ['peach', 'Peach']])}
    ${seg('privacy', privacy ? '1' : '0', [['0', 'Normal'], ['1', 'Blur']])}`;
  if (!q.has('shot')) body.appendChild(bar);
})();
