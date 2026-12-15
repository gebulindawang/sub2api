import type { GroupPlatform } from '@/types'

export interface HomeAgentHighlight {
  id: string
  name: string
  vendor: string
  iconKey: string
  platform?: GroupPlatform
  summary: string
  siteGroupAdvice: string
  badge: string
  supportsCcSwitch: boolean
  openSource: boolean
}

interface HomeAgentHighlightSeed {
  id: string
  name: string | { zh: string; en: string }
  vendor: string
  iconKey: string
  platform?: GroupPlatform
  summary: { zh: string; en: string }
  siteGroupAdvice: { zh: string; en: string }
  supportsCcSwitch: boolean
  openSource?: boolean
}

const HOME_AGENT_HIGHLIGHT_SEEDS: readonly HomeAgentHighlightSeed[] = [
  {
    id: 'claude-code',
    name: 'Claude Code',
    vendor: 'Anthropic',
    iconKey: 'anthropic',
    platform: 'anthropic',
    summary: {
      zh: 'Anthropic 终端编程 Agent，支持 Prompt 缓存。',
      en: 'Anthropic terminal agent with native prompt caching.',
    },
    siteGroupAdvice: {
      zh: 'Anthropic 分组 / 智能路由',
      en: 'Anthropic / Smart Routing',
    },
    supportsCcSwitch: true,
  },
  {
    id: 'codex',
    openSource: true,
    name: 'Codex',
    vendor: 'OpenAI',
    iconKey: 'openai',
    platform: 'openai',
    summary: {
      zh: 'OpenAI 终端与桌面 Agent，自动生成 config.toml。',
      en: 'OpenAI CLI & desktop agent with auto-generated TOML config.',
    },
    siteGroupAdvice: {
      zh: 'OpenAI 分组 / 智能路由',
      en: 'OpenAI / Smart Routing',
    },
    supportsCcSwitch: true,
  },
  {
    id: 'gemini-cli',
    openSource: true,
    name: 'Gemini CLI',
    vendor: 'Google',
    iconKey: 'gemini',
    platform: 'gemini',
    summary: {
      zh: 'Google 开源终端 Agent，原生 /v1beta 协议。',
      en: 'Google open-source terminal agent on native /v1beta.',
    },
    siteGroupAdvice: {
      zh: 'Gemini 分组 / 智能路由',
      en: 'Gemini / Smart Routing',
    },
    supportsCcSwitch: true,
  },
  {
    id: 'grok-build',
    name: 'Grok Build',
    vendor: 'xAI',
    iconKey: 'grok',
    platform: 'grok',
    summary: {
      zh: 'xAI 终端编程 CLI，导入自动补齐 /v1 端点。',
      en: 'xAI terminal coding CLI with automatic /v1 endpoint setup.',
    },
    siteGroupAdvice: {
      zh: 'Grok 分组',
      en: 'Grok group',
    },
    supportsCcSwitch: true,
  },
  {
    id: 'opencode',
    openSource: true,
    name: 'OpenCode',
    vendor: 'Anomaly',
    iconKey: 'opencode',
    summary: {
      zh: '开源多模型终端 TUI，搭配智能路由最省心。',
      en: 'Open-source multi-model TUI, ideal with Smart Routing.',
    },
    siteGroupAdvice: {
      zh: '推荐「智能路由」密钥',
      en: 'Smart Routing key',
    },
    supportsCcSwitch: true,
  },
  {
    id: 'openclaw',
    name: 'OpenClaw',
    vendor: 'OpenClaw',
    iconKey: 'openclaw',
    openSource: true,
    summary: {
      zh: '开源个人 AI 助手与网关，支持 CCS 一键导入。',
      en: 'Open-source personal assistant & gateway with CCS import.',
    },
    siteGroupAdvice: {
      zh: '智能路由 / 对应平台分组',
      en: 'Smart Routing / platform group',
    },
    supportsCcSwitch: true,
  },
  {
    id: 'vscode',
    name: { zh: 'VS Code 扩展', en: 'VS Code Extensions' },
    vendor: 'VS Code',
    iconKey: 'vscode',
    summary: {
      zh: 'Claude / Codex 插件共享 CCS；Cline / Roo 填地址直连。',
      en: 'Official plugins share CC Switch; Cline & Roo use Base URL.',
    },
    siteGroupAdvice: {
      zh: '智能路由 / Anthropic 分组',
      en: 'Smart Routing / Anthropic',
    },
    supportsCcSwitch: false,
  },
  {
    id: 'ccswitch-ecosystem',
    openSource: true,
    name: {
      zh: 'Hermes / Pi / DSH 等 7 款',
      en: 'Hermes / Pi / DSH & 7 more',
    },
    vendor: 'CC Switch',
    iconKey: 'ccswitch',
    summary: {
      zh: '含 Kimi、MiniMax、DeepSeek Harness、Antigravity、Oh My Pi。',
      en: 'Covers Kimi, MiniMax, DeepSeek Harness, Antigravity & Oh My Pi.',
    },
    siteGroupAdvice: {
      zh: '按模型选分组 / 智能路由',
      en: 'Match group / Smart Routing',
    },
    supportsCcSwitch: true,
  },
]

const HOME_AGENT_ORDER = [
  'codex', 'gemini-cli', 'opencode', 'openclaw',
  'vscode', 'ccswitch-ecosystem', 'claude-code', 'grok-build',
]

export function getHomeAgentHighlights(locale: string, _originValue?: string): HomeAgentHighlight[] {
  const zh = locale.toLowerCase().startsWith('zh')
  const pick = (text: { zh: string; en: string }) => (zh ? text.zh : text.en)
  return [...HOME_AGENT_HIGHLIGHT_SEEDS]
    .sort((first, second) => HOME_AGENT_ORDER.indexOf(first.id) - HOME_AGENT_ORDER.indexOf(second.id))
    .map((item) => ({
    id: item.id,
    name: typeof item.name === 'string' ? item.name : pick(item.name),
    vendor: item.vendor,
    iconKey: item.iconKey,
    platform: item.platform,
    summary: pick(item.summary),
    siteGroupAdvice: pick(item.siteGroupAdvice),
    badge: item.supportsCcSwitch
      ? zh ? 'CCS 一键装+导' : 'CCS 1-click'
      : zh ? 'IDE 直连' : 'IDE built-in',
    supportsCcSwitch: item.supportsCcSwitch,
    openSource: item.openSource === true,
  }))
}
