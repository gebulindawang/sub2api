const delegatedAdminPages = new Set([
  '/admin/dashboard', '/admin/users', '/admin/announcements', '/admin/tickets', '/admin/usage',
  '/admin/groups', '/admin/subscriptions', '/admin/accounts', '/admin/proxies',
  '/admin/redeem', '/admin/promo-codes', '/admin/teams',
  '/admin/affiliates', '/admin/affiliates/invites', '/admin/affiliates/rebates', '/admin/affiliates/transfers',
  '/admin/orders', '/admin/orders/dashboard', '/admin/orders/invoices',
  '/admin/ops-center', '/admin/upstream-monitor', '/admin/ops', '/admin/traffic', '/admin/connections',
  '/admin/channels', '/admin/channels/pricing', '/admin/channels/monitor',
  '/admin/channel-operations', '/admin/model-comparison', '/admin/group-cache-tests',
])

export function isDelegatedAdminPage(path: string): boolean {
  const pathname = path.split(/[?#]/, 1)[0].replace(/\/+$/, '')
  return delegatedAdminPages.has(pathname) || /^\/admin\/tickets\/\d+$/.test(pathname)
}
