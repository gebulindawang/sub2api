export const modelFamilies = [
  { id: 'gpt-image', name: 'GPT Image', pattern: /^gpt-image-/i, guide: 'image-generation' },
  { id: 'grok-imagine', name: 'Grok Imagine', pattern: /^grok-imagine-/i, guide: 'video-generation' },
  { id: 'deepseek-tools', name: 'DeepSeek 工具接口', pattern: /^deepseek-tools-/i, guide: 'deepseek-search' },
  { id: 'gpt', name: 'GPT / Codex', pattern: /^(gpt-|codex-)/i, guide: 'codex' },
  { id: 'claude', name: 'Claude', pattern: /^claude-/i, guide: 'claude-code' },
  { id: 'gemini', name: 'Gemini', pattern: /^gemini-/i, guide: 'gemini' },
  { id: 'deepseek', name: 'DeepSeek', pattern: /^deepseek[-/]/i, guide: 'deepseek' },
  { id: 'grok', name: 'Grok', pattern: /^grok-/i, guide: 'quick-start' },
  { id: 'qwen', name: '通义千问 Qwen', pattern: /^qwen/i, guide: 'quick-start' },
  { id: 'glm', name: '智谱 GLM', pattern: /^(?:z-ai\/)?glm-/i, guide: 'quick-start' },
  { id: 'kimi', name: 'Kimi', pattern: /^kimi-/i, guide: 'quick-start' },
  { id: 'minimax', name: 'MiniMax', pattern: /^minimax-/i, guide: 'quick-start' },
  { id: 'doubao', name: '豆包 Seed', pattern: /^doubao-/i, guide: 'quick-start' },
  { id: 'mimo', name: '小米 MiMo', pattern: /^mimo-/i, guide: 'quick-start' },
  { id: 'hy', name: '腾讯混元 HY', pattern: /^hy4/i, guide: 'quick-start' },
  { id: 'longcat', name: 'LongCat', pattern: /^longcat-/i, guide: 'quick-start' },
  { id: 'composer', name: 'Composer', pattern: /^composer-/i, guide: 'quick-start' },
  { id: 'other', name: '其他模型', pattern: /./, guide: 'quick-start' },
]

export function modelFamilyId(model: string): string {
  return modelFamilies.find(family => family.pattern.test(model))?.id ?? 'other'
}

export function findModelFamily(id: unknown) {
  if (typeof id !== 'string') return undefined
  const normalized = id.trim()
  if (!normalized) return undefined
  return modelFamilies.find(family => family.id === normalized)
}

export const publicHomeFaqs = [
  {
    question: '如何选择模型和分组？',
    answer: '先按用途选择模型，再比较支持该模型的分组、计费方式和上下文限制。创建密钥时，选择可用的分组。',
  },
  {
    question: '调用费用如何计算？',
    answer: '文本模型通常按输入和输出 Token 计费。图片、视频和工具可能按张、秒或次计费。实际费用取决于分组倍率、缓存和适用的价格档位。',
  },
  {
    question: '连接失败怎么办？',
    answer: '先核对所选协议的接口地址、密钥和模型 ID，再确认密钥所属分组支持该模型。可在使用记录中查看请求结果。',
  },
]

export function publicHomepage(siteName: string) {
  return {
    title: siteName + '｜AI API 聚合平台与模型目录',
    heading: '一个入口，接入多种 AI 模型',
    description: '在' + siteName + '查看 GPT、Claude、Gemini、Grok、DeepSeek、通义千问、GLM、Kimi、MiniMax 等模型和计费说明，按指南接入 Codex、Claude Code 和 Gemini CLI。',
    intro: siteName + '是面向开发者的 AI API 聚合平台。文本和编程模型涵盖 GPT、Claude、Gemini、Grok、DeepSeek、通义千问、GLM、Kimi、MiniMax、豆包 Seed、小米 MiMo、腾讯混元、LongCat 和 Composer。图片和视频可在目录里查看 GPT Image、Gemini 图像模型和 Grok Imagine。DeepSeek 还提供搜索、网页读取、OCR、语音识别和语音合成接口。',
    faqs: publicHomeFaqs,
  }
}

export const plazaSeo = {
  title: 'AI 模型目录与价格｜GPT、Claude、Gemini、DeepSeek 等',
  heading: 'AI 模型目录与价格',
  description: '查看当前公开的模型 ID、分组和计费说明。按系列查找文本、编程、图像、视频模型和工具接口。',
  intro: '这里列出公开模型广场的全部条目。找到模型后可复制完整 ID，查看适用分组和计费单位。模型价格随分组、时段和计费方式而变化，调用前请核对页面展示。',
}

export function plazaFamilySeo(familyName: string, siteName: string) {
  const heading = `${familyName} 模型目录与价格`
  return {
    heading,
    title: `${heading} - ${siteName}`,
    description: `在${siteName}查看 ${familyName} 的公开模型 ID、适用分组、计费倍率与接入说明，按需复制精确模型名称。`,
  }
}

export const docsSeo: Record<string, { title: string; description: string }> = {
  codex: {
    title: 'Codex API 接入指南｜Base URL、API Key 与模型配置',
    description: '配置 Codex 的 config.toml、API Key 和模型 ID，通过 OpenAI Responses 接口连接本站，并排查鉴权和流式连接问题。',
  },
  'claude-code': {
    title: 'Claude Code API 配置指南｜接入 Anthropic Messages',
    description: '使用本站 API Key 配置 Claude Code，查看 ANTHROPIC_BASE_URL、ANTHROPIC_AUTH_TOKEN 和模型 ID 的填写方法。',
  },
  gemini: {
    title: 'Gemini API 接入指南｜原生接口、模型列表与流式调用',
    description: '通过 /v1beta 调用 Gemini 原生 API，查看密钥可用模型、发送生成请求，并配置 Gemini CLI。',
  },
  deepseek: {
    title: 'DeepSeek API 接入指南｜模型 ID、请求示例与工具接口',
    description: '查询本站 API Key 可用的 DeepSeek 模型，用 OpenAI 兼容接口发送请求，查看搜索、网页读取、语音和 OCR 工具说明。',
  },
  pricing: {
    title: 'AI API 价格怎么算｜Token、缓存、图像、视频与工具计费',
    description: '了解输入、输出和缓存 Token 的计费方法，以及图片、视频和独立工具在不同价卡下的计费单位。',
  },
}
