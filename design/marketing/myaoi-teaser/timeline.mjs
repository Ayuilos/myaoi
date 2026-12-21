// Single source of truth for Myaoi (喵译) v0.3.1 teaser film timeline, palettes, and EN/ZH copy.
// BPM = 150 -> quarter beat = 0.400s, 8th = 0.200s, 16th = 0.100s, rapid roll = 0.066667s (4 frames @ 60fps).

export const FPS = 60;
export const DUR = 7.20;
export const BPM = 150;

export const COLORS = {
  cerulean: '#2E77B8',
  ceruleanBright: '#1E6AD4',
  ceruleanDeep: '#07142B',
  ceruleanSky: '#5CA8E6',
  ceruleanGlow: '#6CB4EE',
  ink: '#141210',
  inkDark: '#0C0D10',
  inkPanel: '#151922',
  inkCard: '#12151C',
  white: '#FFFFFF',
  light: '#F5F5F7',
  coolBg: '#E9EFF7',
  kakiStart: '#D65E3A',
  kakiMid: '#9E3D26',
  kakiEnd: '#5C2420',
  kakiApricot: '#F18F50',
  sage: '#2E6F5E',
  sageLight: '#7CC2AE',
  sageBg: 'rgba(124, 194, 174, 0.18)',
  sageBorder: 'rgba(124, 194, 174, 0.44)',
};

export const THEMES = [
  { id: 'kaki',     name: 'Kaki',     zh: '柿染', bg: '#BC5638', grad: ['#D65E3A', '#632E2B'], fg: '#FFFFFF', border: 'rgba(255,255,255,0.22)' },
  { id: 'cerulean', name: 'Cerulean', zh: '晴空', bg: '#2E77B8', grad: ['#4B95D6', '#1D5C98'], fg: '#FFFFFF', border: 'rgba(255,255,255,0.22)' },
  { id: 'matcha',   name: 'Matcha',   zh: '竹青', bg: '#3B7A57', grad: ['#4E966D', '#285A3F'], fg: '#FFFFFF', border: 'rgba(255,255,255,0.22)' },
  { id: 'obsidian', name: 'Obsidian', zh: '水墨', bg: '#26262B', grad: ['#34343B', '#18181C'], fg: '#E8E6E1', border: 'rgba(232,230,225,0.34)' },
  { id: 'nord',     name: 'Nord',     zh: '冷岩', bg: '#4A6B8A', grad: ['#6489AC', '#35506B'], fg: '#FFFFFF', border: 'rgba(255,255,255,0.22)' },
  { id: 'rose',     name: 'Rose',     zh: '暮樱', bg: '#A84E68', grad: ['#C56883', '#7E354B'], fg: '#FFFFFF', border: 'rgba(255,255,255,0.22)' },
];

// Exact cut schedule (seconds). Shared with mix.py so audio hits land at 0ms offset.
export const CUTS = [
  // Act I — 9-cut percussive flash burst (4 frames @ 60fps each)
  { id: '01_crosshair',   t0: 0.000, t1: 0.067 },
  { id: '02_gradient',    t0: 0.067, t1: 0.133 },
  { id: '03_pill_input',  t0: 0.133, t1: 0.200 },
  { id: '04_mode_pills',  t0: 0.200, t1: 0.267 },
  { id: '05_dark_mark',   t0: 0.267, t1: 0.333 },
  { id: '06_hotkey_bar',  t0: 0.333, t1: 0.400 },
  { id: '07_ascii_grid',  t0: 0.400, t1: 0.467 },
  { id: '08_giant_type',  t0: 0.467, t1: 0.533 },
  { id: '09_scanlines',   t0: 0.533, t1: 0.600 },

  // Act II — 4-beat action verb staccato (8 frames @ 60fps each)
  { id: '10_verb_1',      t0: 0.600, t1: 0.733 },
  { id: '11_verb_2',      t0: 0.733, t1: 0.867 },
  { id: '12_verb_3',      t0: 0.867, t1: 1.000 },
  { id: '13_verb_4',      t0: 1.000, t1: 1.133 },

  // Act III — Texture, v0.3 art plate, capability column, 6 themes, v0.3.1 TTS & Theme Studio
  { id: '14_matrix_pulse',t0: 1.133, t1: 1.267 },
  { id: '15_sky_art',     t0: 1.267, t1: 1.433 },
  { id: '16_cap_col_1',   t0: 1.433, t1: 1.600 },
  { id: '17_six_themes',  t0: 1.600, t1: 1.800 },
  { id: '18_tts_wave',    t0: 1.800, t1: 2.000 },
  { id: '19_theme_stack', t0: 2.000, t1: 2.200 },
  { id: '20_native_perf', t0: 2.200, t1: 2.400 },

  // Act IV — 3 native desktop hero close-ups + breather + Bayer pixel sky + editorial card
  { id: '21_desktop_split',   t0: 2.400, t1: 2.667 },
  { id: '22_desktop_ocr',     t0: 2.667, t1: 2.933 },
  { id: '23_breather',        t0: 2.933, t1: 3.233 },
  { id: '24_bayer_sky',       t0: 3.233, t1: 3.533 },
  { id: '25_desktop_privacy', t0: 3.533, t1: 3.967 },
  { id: '26_dotted_tagline',  t0: 3.967, t1: 4.400 },

  // Act V — Climax kinetic marquee, bilingual/privacy token matrix, capability finale
  { id: '27_marquee',         t0: 4.400, t1: 4.833 },
  { id: '28_token_matrix',    t0: 4.833, t1: 5.333 },
  { id: '29_cap_col_finale',  t0: 5.333, t1: 5.867 },

  // Act VI — Hard silence drop, tactile pop & brand lockup resolve
  { id: '30_finale_lockup',   t0: 5.867, t1: 7.200 },
];

export const COPY = {
  en: {
    brand: 'Myaoi',
    brandShort: 'Myaoi',
    crosshairStack: ['Translate', 'Capture', 'Speak'],
    inputPlaceholder: 'Ask or translate…',
    modePills: { left1: 'Rewrite', left2: 'Translate', right: 'OCR' },
    verbs: ['Translate', 'Capture', 'Speak', 'Replace'],
    marqueeTop: 'MYAOI · NATIVE AI · MYAOI · NATIVE AI · ',
    marqueeBot: 'NATIVE AI · MYAOI · NATIVE AI · MYAOI · ',
    capsTop: ['Translate', 'Rewrite', 'Freeze OCR', 'Parallel Flow'],
    capsBot: ['Privacy Mask', 'AI Speech', 'Theme Studio', 'CLI & MCP'],
    ttsHeader: '⌘S · AI Speech Readout',
    ttsSub: 'System Offline · Fish Audio · Local Cache',
    ttsBadge: 'Speaking · 1.0×',
    themeStack: [
      { title: 'Kaki Persimmon', sub: 'Warm paper · Classic brand accent', color: '#BC5638' },
      { title: 'Matcha Forest', sub: 'Bookish serif · Soft frosted blur', color: '#3B7A57' },
      { title: 'AI Theme Studio', sub: 'Liquid Glass & WCAG AA · Live hot-swap', color: '#2E77B8', active: true },
      { title: 'Obsidian Ink', sub: 'E-Ink solid contrast · Pure focus', color: '#3A3A40' },
      { title: 'myaoi cli theme', sub: 'Zero-restart scriptable CLI & MCP', color: '#4A6B8A' },
    ],
    perfBadge: '⌥M · <10MB',
    splitTabs: ['Translate', 'Parallel', 'Rewrite', 'OCR'],
    splitSource: 'Summon anywhere, stream in parallel, replace in place.',
    splitColA: 'TRANSLATION · 中文',
    splitBodyA: '一呼即达，并行流式输出，按 ⌘↵ 原地替换并还原剪贴板。',
    splitColB: 'KEY POINTS',
    splitBullets: ['<10MB Native Go + MyGo', 'Stage-Branch Parallel', 'Clipboard Auto-Restored'],
    splitReplaceBtn: '⌘↵ Replace',
    splitFooterHint: '⌘C Copy   ·   ⌘S Speak',
    islandStatus: 'Translating · Silk-Light Rail',
    ocrHudMode: 'Vision / GLM-OCR',
    ocrHudBtn: 'Translate ↵',
    ocrDim: '720 × 260',
    ocrSample: 'Freeze any chart, slide, or video subtitle.',
    ocrSub: '⌥⇧M → Freeze Screen → Offline Vision / GLM-OCR',
    privacyBadge: '🛡 Masked 3 · AES-256-GCM Local Vault',
    privacyTitle: 'Pre-Send Privacy Masking',
    privacySub: 'Secrets & PII masked locally before leaving your Mac or PC',
    privacyLines: [
      { pre: 'Deploy key ', chip: '[API_KEY_1]', post: ' verified for build' },
      { pre: 'Notify ', chip: '[EMAIL_1]', post: ' on node ' },
      { pre: 'Internal host ', chip: '[IP_1]', post: ' → restored live' },
    ],
    taglineL1: 'Native Spotlight AI translation, OCR & pipelines.',
    taglineL2: 'Local-first on macOS, Windows & Linux.',
    endSub: 'myaoi.ayuilos.me · macOS / Windows / Linux',
    tokenSteps: [
      [
        ['Spot', 'dark'], ['light', 'slate'], ['trans', 'blue'], ['late', 'dark'], ['sk-live-9f', 'sage'], ['in', 'dark'], ['place', 'slate'],
        ['Freeze', 'blue'], ['screen', 'dark'], ['OCR', 'slate'], ['alice@corp', 'sage'], ['stream', 'dark'], ['60fps', 'blue'],
        ['Stage', 'slate'], ['Branch', 'blue'], ['10.0.4.12', 'sage'], ['Native', 'dark'], ['Go', 'blue'], ['MyGo', 'slate'],
        ['AI', 'dark'], ['Speech', 'blue'], ['Liquid', 'slate'], ['Glass', 'dark'], ['CLI', 'blue'], ['MCP', 'dark'],
      ],
      [
        ['划词', 'blue'], ['秒译', 'blue'], ['trans', 'dark'], ['late', 'slate'], ['🛡 API_KEY', 'sage'], ['原地', 'blue'], ['替换', 'slate'],
        ['Freeze', 'dark'], ['冻屏', 'blue'], ['OCR', 'blue'], ['🛡 EMAIL', 'sage'], ['stream', 'dark'], ['60fps', 'slate'],
        ['并行', 'blue'], ['流水线', 'blue'], ['🛡 IP_1', 'sage'], ['<10MB', 'dark'], ['Go', 'slate'], ['MyGo', 'blue'],
        ['语音', 'blue'], ['朗读', 'slate'], ['Liquid', 'dark'], ['Glass', 'blue'], ['CLI', 'slate'], ['MCP', 'blue'],
      ],
      [
        ['划词', 'blue'], ['秒译', 'slate'], ['⌥M', 'blue'], ['Spotlight', 'dark'], ['🛡 API_KEY', 'sage'], ['⌘↵', 'blue'], ['替换', 'blue'],
        ['时停', 'blue'], ['识字', 'blue'], ['⌥⇧M', 'slate'], ['🛡 EMAIL', 'sage'], ['流式', 'blue'], ['还原', 'dark'],
        ['双栏', 'slate'], ['对照', 'blue'], ['🛡 VAULT', 'sage'], ['Native', 'blue'], ['Go', 'dark'], ['MyGo', 'slate'],
        ['⌘S', 'blue'], ['朗读', 'blue'], ['主题', 'slate'], ['工坊', 'blue'], ['myaoi', 'dark'], ['mcp', 'blue'],
      ],
      [
        ['Myaoi', 'blue'], ['喵译', 'blue'], ['划词', 'slate'], ['直译', 'blue'], ['🛡 Masked 3', 'sage'], ['⌘↵', 'blue'], ['Replace', 'dark'],
        ['冻屏', 'slate'], ['OCR', 'blue'], ['GLM-OCR', 'dark'], ['🛡 Local', 'sage'], ['60fps', 'blue'], ['Speak', 'blue'],
        ['Kaki', 'dark'], ['Cerulean', 'blue'], ['Matcha', 'sage'], ['Nord', 'slate'], ['Rose', 'dark'], ['Glass', 'blue'],
        ['<10MB', 'blue'], ['macOS', 'dark'], ['Windows', 'slate'], ['Linux', 'blue'], ['CLI', 'dark'], ['MCP', 'blue'],
      ],
    ],
  },
  zh: {
    brand: 'Myaoi 喵译',
    brandShort: '喵译',
    crosshairStack: ['翻译', '截屏', '朗读'],
    inputPlaceholder: '划词或输入即译…',
    modePills: { left1: '重排', left2: '翻译', right: '截屏' },
    verbs: ['翻译', '截屏', '朗读', '替换'],
    marqueeTop: 'MYAOI · 喵译 · MYAOI · 喵译 · ',
    marqueeBot: '喵译 · MYAOI · 喵译 · MYAOI · ',
    capsTop: ['划词秒译', '语气重排', '冻屏 OCR', '并行流水线'],
    capsBot: ['隐私脱敏', 'AI 语音朗读', 'AI 主题工坊', 'CLI & MCP'],
    ttsHeader: '⌘S · AI 语音朗读',
    ttsSub: '60fps 灵动声波 · 本地零延迟缓存',
    ttsBadge: '朗读中 · 1.0×',
    themeStack: [
      { title: '柿染 Kaki', sub: '暖纸赤陶 · 经典品牌强调色', color: '#BC5638' },
      { title: '竹青 Matcha', sub: '书卷衬线 · 柔和毛玻璃质感', color: '#3B7A57' },
      { title: 'AI 主题工坊', sub: '一句话生成明暗双色与液态玻璃', color: '#2E77B8', active: true },
      { title: '水墨 Obsidian', sub: '极简墨水屏 · 纯净实底阅读', color: '#3A3A40' },
      { title: 'myaoi cli theme', sub: '全窗口零重启实时热切', color: '#4A6B8A' },
    ],
    perfBadge: '⌥M · <10MB 原生',
    splitTabs: ['翻译', '并行对照', '重排', '截屏'],
    splitSource: 'Summon anywhere, stream in parallel, replace in place.',
    splitColA: '译文 · 中文',
    splitBodyA: '一呼即达，并行流式输出，按 ⌘↵ 原地替换并自动恢复剪贴板。',
    splitColB: '核心要点',
    splitBullets: ['小于 10MB 纯 Go 原生', '串并联多路流水线', '替换后自动还原剪贴板'],
    splitReplaceBtn: '⌘↵ 原地替换',
    splitFooterHint: '⌘C 复制   ·   ⌘S 朗读',
    islandStatus: '翻译流式输出 · 灵动岛同步',
    ocrHudMode: '本机 Vision / GLM-OCR',
    ocrHudBtn: '识别并翻译 ↵',
    ocrDim: '720 × 260',
    ocrSample: 'Freeze any chart, slide, or video subtitle.',
    ocrSub: '⌥⇧M → 全屏时停框选 → 本机 Vision / GLM-OCR',
    privacyBadge: '🛡 已本地脱敏 3 项 · 密钥永不出境',
    privacyTitle: '发送前可逆隐私脱敏',
    privacySub: 'API 密钥与个人隐私在发往 AI 前自动本地替换、流式还原',
    privacyLines: [
      { pre: '部署密钥 ', chip: '[API_KEY_1]', post: ' 已在本地拦截保护' },
      { pre: '通知邮箱 ', chip: '[EMAIL_1]', post: ' 仅传占位符' },
      { pre: '内网节点 ', chip: '[IP_1]', post: ' → 返回时自动还原' },
    ],
    taglineL1: '一呼即达的原生桌面 AI 翻译、识图与流水线。',
    taglineL2: '本地优先 · 支持 macOS / Windows / Linux',
    endSub: 'myaoi.ayuilos.me · macOS / Windows / Linux',
    tokenSteps: [
      [
        ['Spot', 'dark'], ['light', 'slate'], ['trans', 'blue'], ['late', 'dark'], ['sk-live-9f', 'sage'], ['in', 'dark'], ['place', 'slate'],
        ['Freeze', 'blue'], ['screen', 'dark'], ['OCR', 'slate'], ['alice@corp', 'sage'], ['stream', 'dark'], ['60fps', 'blue'],
        ['Stage', 'slate'], ['Branch', 'blue'], ['10.0.4.12', 'sage'], ['Native', 'dark'], ['Go', 'blue'], ['MyGo', 'slate'],
        ['AI', 'dark'], ['Speech', 'blue'], ['Liquid', 'slate'], ['Glass', 'dark'], ['CLI', 'blue'], ['MCP', 'dark'],
      ],
      [
        ['划词', 'blue'], ['秒译', 'blue'], ['trans', 'dark'], ['late', 'slate'], ['🛡 API_KEY', 'sage'], ['原地', 'blue'], ['替换', 'slate'],
        ['Freeze', 'dark'], ['冻屏', 'blue'], ['识字', 'blue'], ['🛡 EMAIL', 'sage'], ['流式', 'dark'], ['60fps', 'slate'],
        ['并行', 'blue'], ['流水线', 'blue'], ['🛡 IP_1', 'sage'], ['<10MB', 'dark'], ['原生', 'slate'], ['Go', 'blue'],
        ['语音', 'blue'], ['朗读', 'slate'], ['液态', 'dark'], ['玻璃', 'blue'], ['CLI', 'slate'], ['MCP', 'blue'],
      ],
      [
        ['划词', 'blue'], ['秒译', 'slate'], ['⌥M', 'blue'], ['聚焦面板', 'dark'], ['🛡 密钥保护', 'sage'], ['⌘↵', 'blue'], ['替换', 'blue'],
        ['时停', 'blue'], ['截屏', 'blue'], ['⌥⇧M', 'slate'], ['🛡 邮箱脱敏', 'sage'], ['流式', 'blue'], ['还原', 'dark'],
        ['双栏', 'slate'], ['对照', 'blue'], ['🛡 本地保险箱', 'sage'], ['极速', 'blue'], ['Go', 'dark'], ['MyGo', 'slate'],
        ['⌘S', 'blue'], ['朗读', 'blue'], ['主题', 'slate'], ['工坊', 'blue'], ['myaoi', 'dark'], ['mcp', 'blue'],
      ],
      [
        ['Myaoi', 'blue'], ['喵译', 'blue'], ['划词', 'slate'], ['直译', 'blue'], ['🛡 已脱敏 3', 'sage'], ['⌘↵', 'blue'], ['原地替换', 'dark'],
        ['冻屏', 'slate'], ['OCR', 'blue'], ['GLM-OCR', 'dark'], ['🛡 本地优先', 'sage'], ['60fps', 'blue'], ['朗读', 'blue'],
        ['柿染', 'dark'], ['晴空', 'blue'], ['竹青', 'sage'], ['冷岩', 'slate'], ['暮樱', 'dark'], ['液态玻璃', 'blue'],
        ['<10MB', 'blue'], ['macOS', 'dark'], ['Windows', 'slate'], ['Linux', 'blue'], ['CLI', 'dark'], ['MCP', 'blue'],
      ],
    ],
  },
};

export function findCut(t) {
  const clamped = Math.max(0, Math.min(DUR - 1e-6, t));
  for (let i = 0; i < CUTS.length; i++) {
    if (clamped >= CUTS[i].t0 && clamped < CUTS[i].t1) {
      return { index: i, cut: CUTS[i], local: clamped - CUTS[i].t0, p: (clamped - CUTS[i].t0) / (CUTS[i].t1 - CUTS[i].t0) };
    }
  }
  const last = CUTS[CUTS.length - 1];
  return { index: CUTS.length - 1, cut: last, local: last.t1 - last.t0, p: 1 };
}
