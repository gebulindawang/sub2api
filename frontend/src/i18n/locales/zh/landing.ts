export default {
  batchImageGuide: {
    title: '图片批量生成',
    description: '一次提交多条提示词，任务完成后可统一下载图片结果'
  },
  // Home Page
  home: {
    viewDocs: '查看文档',
    docs: '文档',
    switchToLight: '切换到浅色模式',
    switchToDark: '切换到深色模式',
    dashboard: '控制台',
    login: '登录',
    getStarted: '立即开始',
    goToDashboard: '进入控制台',
    // 面向用户的价值主张
    heroSubtitle: '把想法接入',
    heroDescription: '从 DeepSeek、通义千问到 GPT、Claude、Gemini 与 Grok，用统一 API 接入你的 AI 工作流。',
    chapters: {
      navigation: '首页章节',
      intro: '概览',
      gateway: '面向开发者的 AI API 网关',
      heroAccent: '更广的模型世界',
      models: '模型生态',
      quickStart: '快速接入',
      tools: '开发工具',
      requestExample: '请求示例'
    },
    // 演示指标之外，其余数字来自接口。
    stats: {
      title: '数据概览',
      models: '可用模型',
      platforms: '接入平台',
      groups: '可用分组',
      balance: '账户余额',
      requests: '累计 API 调用',
      requestsValue: '91.6 亿',
      uptime: '服务在线率',
      uptimeValue: '99.9%'
    },
    ecosystem: {
      title: '用你熟悉的工具接入',
      coding: '编程工具',
      apps: '桌面与移动客户端',
      pauseScroll: '暂停滚动',
      directImport: '支持一键导入',
      subtitle: '通过 OpenAI、Anthropic 或 Gemini 协议接入。点击工具查看配置指南。'
    },
    pricing: {
      title: '透明定价，按量计费',
      subtitle: '以下为当前站内公开模型标准时段单价（美元 / 百万 Token）；部分模型含分时倍率，详见模型广场。',
      model: '模型',
      input: '输入 / 1M',
      cacheRead: '缓存输入 / 1M',
      output: '输出 / 1M',
      viewAll: '查看全部 {count} 个模型'
    },
    // 使用指引：三步接入
    quickStart: {
      title: '三步接入 API',
      description: '创建密钥、配置地址、发送请求，示例字段与本站接口一致。',
      createKey: {
        title: '创建 API Key',
        description: '在控制台的 API 密钥页新建密钥；密钥只在创建时完整展示，请立即保存到环境变量。',
        openKeys: '前往密钥管理'
      },
      config: {
        title: '配置 Base URL',
        description: 'OpenAI 兼容 SDK 把 base_url 设为下面的地址；直接发 HTTP 请求时使用完整端点。'
      },
      request: {
        title: '发送第一个请求',
        description: '支持 OpenAI、Anthropic 与 Gemini 原生协议，按需切换语言与接口查看完整示例。',
        docs: '查看完整接口文档',
        protocolLabel: '选择 API 协议',
        languageLabel: '选择示例语言',
        copyEndpoint: '点击复制端点地址'
      }
    },
    agentSetup: {
      navLabel: 'Agent 配置',
      title: '开源工具与 AI Agent',
      description: '从 Codex、Gemini CLI、OpenCode 到 OpenClaw 和 VS Code，浏览更多可接入的开发工具与配置指南。',
      viewAll: '完整配置指南',
      viewGuide: '查看配置',
      openSource: '开源项目',
      ccSwitchStrip: '原生支持 CC Switch（14 款应用）与 magpie（一次导入全 Agent 通用）一键接入。',
      openCcSwitchGuide: '4 步图解',
      openMagpieConnect: 'magpie 导入'
    },
    footer: {
      aboutUs: '关于我们',
      allRightsReserved: '保留所有权利。',
      riskStrip: '本站提供按原样的 API 中转。输出不代表本站立场。禁止违法、未成年人有害内容及无人工审核的高风险自动化场景。'
    }
  },

  // Key Usage Query Page
  keyUsage: {
    title: 'API Key 用量查询',
    subtitle: '输入您的 API Key 以查看实时消费金额与使用状态',
    placeholder: 'sk-ant-mirror-xxxxxxxxxxxx',
    query: '查询',
    querying: '查询中...',
    privacyNote: '您的 Key 仅在浏览器本地处理，不会被存储',
    dateRange: '统计范围:',
    dateRangeToday: '今日',
    dateRange7d: '7 天',
    dateRange30d: '30 天',
    dateRange90d: '90 天',
    dateRangeCustom: '自定义',
    apply: '应用',
    used: '已使用',
    detailInfo: '详细信息',
    tokenStats: 'Token 统计',
    dailyDetail: '按日明细',
    modelStats: '模型用量统计',
    // Table headers
    date: '日期',
    model: '模型',
    requests: '请求数',
    inputTokens: '输入 Tokens',
    outputTokens: '输出 Tokens',
    cacheCreationTokens: '缓存创建',
    cacheReadTokens: '缓存读取',
    cacheWriteTokens: '缓存写入',
    totalTokens: '总 Tokens',
    cost: '费用',
    // Status
    quotaMode: 'Key 限额模式',
    walletBalance: '钱包余额',
    // Ring card titles
    totalQuota: '总额度',
    limit5h: '5 小时限额',
    limitDaily: '日限额',
    limit7d: '7 天限额',
    limitWeekly: '周限额',
    limitMonthly: '月限额',
    // Detail rows
    remainingQuota: '剩余额度',
    expiresAt: '过期时间',
    todayExpires: '(今日到期)',
    daysLeft: '({days} 天)',
    usedQuota: '已用额度',
    resetNow: '即将重置',
    subscriptionType: '订阅类型',
    subscriptionExpires: '订阅到期',
    // Usage stat cells
    todayRequests: '今日请求',
    todayInputTokens: '今日输入',
    todayOutputTokens: '今日输出',
    todayTokens: '今日 Tokens',
    todayCacheCreation: '今日缓存创建',
    todayCacheRead: '今日缓存读取',
    todayCost: '今日费用',
    rpmTpm: 'RPM / TPM',
    totalRequests: '累计请求',
    totalInputTokens: '累计输入',
    totalOutputTokens: '累计输出',
    totalTokensLabel: '累计 Tokens',
    totalCacheCreation: '累计缓存创建',
    totalCacheRead: '累计缓存读取',
    totalCost: '累计费用',
    avgDuration: '平均耗时',
    // Messages
    enterApiKey: '请输入 API Key',
    querySuccess: '查询成功',
    queryFailed: '查询失败',
    queryFailedRetry: '查询失败，请稍后重试',
    noDailyUsage: '暂无按日用量数据',
  },

  // Setup Wizard
  setup: {
    title: 'Sub2API 安装向导',
    description: '配置您的 Sub2API 实例',
    database: {
      title: '数据库配置',
      description: '连接到您的 PostgreSQL 数据库',
      host: '主机',
      port: '端口',
      username: '用户名',
      password: '密码',
      databaseName: '数据库名称',
      sslMode: 'SSL 模式',
      passwordPlaceholder: '密码',
      ssl: {
        disable: '禁用',
        require: '要求',
        verifyCa: '验证 CA',
        verifyFull: '完全验证'
      }
    },
    redis: {
      title: 'Redis 配置',
      description: '连接到您的 Redis 服务器',
      host: '主机',
      port: '端口',
      username: '用户名（可选）',
      password: '密码（可选）',
      database: '数据库',
      usernamePlaceholder: '默认用户留空',
      passwordPlaceholder: '密码',
      enableTls: '启用 TLS',
      enableTlsHint: '连接 Redis 时使用 TLS（公共 CA 证书）'
    },
    admin: {
      title: '管理员账户',
      description: '创建您的管理员账户',
      email: '邮箱',
      password: '密码',
      confirmPassword: '确认密码',
      passwordPlaceholder: '至少 8 个字符',
      confirmPasswordPlaceholder: '确认密码',
      passwordMismatch: '密码不匹配'
    },
    ready: {
      title: '准备安装',
      description: '检查您的配置并完成安装',
      database: '数据库',
      redis: 'Redis',
      adminEmail: '管理员邮箱'
    },
    status: {
      testing: '测试中...',
      success: '连接成功',
      testConnection: '测试连接',
      installing: '安装中...',
      completeInstallation: '完成安装',
      completed: '安装完成！',
      redirecting: '正在跳转到登录页面...',
      restarting: '服务正在重启，请稍候...',
      timeout: '服务重启时间超出预期，请手动刷新页面。'
    }
  },

  // Common
}
