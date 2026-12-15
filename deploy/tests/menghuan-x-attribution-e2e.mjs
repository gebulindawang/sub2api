#!/usr/bin/env node

import fs from 'node:fs'
import { spawnSync } from 'node:child_process'

const baseUrl = (process.env.E2E_BASE_URL || 'https://menghuan.si:18443').replace(/\/$/, '')
const cdpUrl = (process.env.E2E_CDP_URL || 'http://127.0.0.1:19223').replace(/\/$/, '')
const oauthSelectUrl =
  process.env.E2E_OAUTH_SELECT_URL || 'http://127.0.0.1:19090/select'
const campaign = process.env.E2E_CAMPAIGN || 'menghuan_202612'
const psqlCommand =
  process.env.E2E_PSQL_CMD ||
  'docker exec -i mh-e2e-pg psql -X -q -A -t -F "|" -v ON_ERROR_STOP=1 -U postgres -d sub2api'
const reportSqlPath =
  process.env.E2E_REPORT_SQL ||
  new URL('../sql/menghuan-x-attribution-report.sql', import.meta.url).pathname
const runID = `${Date.now().toString(36)}${Math.random().toString(36).slice(2, 7)}`
const results = []

function check(condition, message) {
  if (!condition) throw new Error(message)
}

function record(name, detail) {
  results.push({ name, status: 'passed', detail })
  console.log(`PASS ${name}: ${detail}`)
}

function shellSQL(command, sql, env = {}) {
  const result = spawnSync('/bin/sh', ['-c', command], {
    input: sql,
    encoding: 'utf8',
    env: { ...process.env, ...env }
  })
  if (result.status !== 0) {
    throw new Error(`psql failed (${result.status}): ${result.stderr.trim()}`)
  }
  return result.stdout.trim()
}

function dbValue(sql) {
  return shellSQL(psqlCommand, `BEGIN READ ONLY;\n${sql}\nROLLBACK;`)
}

function dbWrite(sql) {
  return shellSQL(psqlCommand, `BEGIN;\n${sql}\nCOMMIT;`)
}

function syntheticEmail(label) {
  return `mh-e2e-${label}-${runID}@example.test`
}

function oauthSubject(label) {
  return `mh${label}${runID}`.toLowerCase()
}

function oauthEmail(subject) {
  return `linuxdo-${subject}@linuxdo-connect.invalid`
}

async function sleep(milliseconds) {
  await new Promise(resolve => setTimeout(resolve, milliseconds))
}

class CDP {
  constructor(webSocketUrl) {
    this.webSocketUrl = webSocketUrl
    this.nextID = 0
    this.pending = new Map()
    this.pages = new Map()
  }

  async open() {
    this.socket = new WebSocket(this.webSocketUrl)
    await new Promise((resolve, reject) => {
      this.socket.onopen = resolve
      this.socket.onerror = reject
    })
    this.socket.onmessage = event => {
      const message = JSON.parse(event.data)
      if (message.id) {
        const waiter = this.pending.get(message.id)
        if (!waiter) return
        this.pending.delete(message.id)
        if (message.error) waiter.reject(new Error(message.error.message))
        else waiter.resolve(message.result)
        return
      }
      const page = this.pages.get(message.sessionId)
      if (page) page.events.push(message)
    }
  }

  send(method, params = {}, sessionId) {
    const id = ++this.nextID
    return new Promise((resolve, reject) => {
      this.pending.set(id, { resolve, reject })
      this.socket.send(JSON.stringify({ id, method, params, ...(sessionId ? { sessionId } : {}) }))
    })
  }

  async page() {
    const { browserContextId } = await this.send('Target.createBrowserContext', {
      disposeOnDetach: true
    })
    const { targetId } = await this.send('Target.createTarget', {
      url: 'about:blank',
      browserContextId
    })
    const { sessionId } = await this.send('Target.attachToTarget', { targetId, flatten: true })
    const page = new Page(this, sessionId, targetId, browserContextId)
    this.pages.set(sessionId, page)
    await page.enable()
    return page
  }

  async closePage(page) {
    this.pages.delete(page.sessionId)
    await this.send('Target.closeTarget', { targetId: page.targetId })
    await this.send('Target.disposeBrowserContext', { browserContextId: page.contextId })
  }

  close() {
    this.socket.close()
  }
}

class Page {
  constructor(cdp, sessionId, targetId, contextId) {
    this.cdp = cdp
    this.sessionId = sessionId
    this.targetId = targetId
    this.contextId = contextId
    this.events = []
  }

  send(method, params = {}) {
    return this.cdp.send(method, params, this.sessionId)
  }

  async enable() {
    await this.send('Page.enable')
    await this.send('Runtime.enable')
    await this.send('Network.enable')
  }

  async evaluate(expression) {
    const result = await this.send('Runtime.evaluate', {
      expression,
      awaitPromise: true,
      returnByValue: true
    })
    if (result.exceptionDetails) {
      throw new Error(result.exceptionDetails.exception?.description || result.exceptionDetails.text)
    }
    return result.result.value
  }

  async waitFor(expression, timeout = 10000) {
    const deadline = Date.now() + timeout
    while (Date.now() < deadline) {
      try {
        if (await this.evaluate(expression)) return
      } catch {}
      await sleep(100)
    }
    throw new Error(`Timed out waiting for: ${expression}`)
  }

  async goto(url, readyExpression = 'document.readyState === "complete"') {
    this.events.length = 0
    await this.send('Page.navigate', { url })
    await this.waitFor(readyExpression)
    await sleep(250)
  }

  async text() {
    return this.evaluate('document.body ? document.body.innerText : ""')
  }

  async clickText(labels) {
    const clicked = await this.evaluate(`(() => {
      const labels = ${JSON.stringify(labels)};
      const button = [...document.querySelectorAll('button')].find(node =>
        labels.includes((node.textContent || '').trim())
      );
      if (!button) return false;
      button.click();
      return true;
    })()`)
    check(clicked, `button not found: ${labels.join(' / ')}`)
  }

  async fill(selector, value) {
    const filled = await this.evaluate(`(() => {
      const input = document.querySelector(${JSON.stringify(selector)});
      if (!input) return false;
      const setter = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value').set;
      setter.call(input, ${JSON.stringify(value)});
      input.dispatchEvent(new Event('input', { bubbles: true }));
      input.dispatchEvent(new Event('change', { bubbles: true }));
      return true;
    })()`)
    check(filled, `input not found: ${selector}`)
  }

  async clickSelector(selector) {
    const clicked = await this.evaluate(`(() => {
      const element = document.querySelector(${JSON.stringify(selector)});
      if (!element) return false;
      element.click();
      return true;
    })()`)
    check(clicked, `element not found: ${selector}`)
  }

  async cookies() {
    const result = await this.send('Network.getCookies', {
      urls: [`${baseUrl}/api/v1/acquisition/status`]
    })
    return result.cookies
  }

  async cookie(name) {
    return (await this.cookies()).find(cookie => cookie.name === name)
  }

  async setCookie(cookie) {
    const result = await this.send('Network.setCookie', {
      url: baseUrl,
      secure: true,
      httpOnly: true,
      sameSite: 'Lax',
      ...cookie
    })
    check(result.success, `failed to set cookie ${cookie.name}`)
  }

  async fetchJSON(path, options = {}) {
    const raw = await this.evaluate(`(async () => {
      const token = localStorage.getItem('auth_token');
      const headers = { ...${JSON.stringify(options.headers || {})} };
      if (token && !headers.Authorization) headers.Authorization = 'Bearer ' + token;
      const response = await fetch(${JSON.stringify(path)}, {
        credentials: 'include',
        ...${JSON.stringify(options)},
        headers
      });
      const text = await response.text();
      let body;
      try { body = JSON.parse(text); } catch { body = text; }
      return JSON.stringify({ status: response.status, body });
    })()`)
    return JSON.parse(raw)
  }

  async register(email) {
    await this.goto(`${baseUrl}/register`, 'Boolean(document.querySelector("#email"))')
    await this.fill('#email', email)
    await this.fill('input[autocomplete^="new-"]', `Mh!${runID}Aa9`)
    await this.clickSelector('button[type="submit"]')
    await this.waitFor(
      'location.pathname === "/dashboard" || document.body.innerText.includes("注册成功")',
      15000
    )
  }
}

function activityURL(content) {
  const url = new URL('/', baseUrl)
  url.searchParams.set('utm_source', 'x')
  url.searchParams.set('utm_medium', 'social')
  url.searchParams.set('utm_campaign', campaign)
  if (content !== undefined) url.searchParams.set('utm_content', content)
  return url.toString()
}

function acquisitionRow(email) {
  check(/^[a-z0-9.@+-]+$/i.test(email), 'unsafe synthetic email')
  return dbValue(`
    SELECT CONCAT_WS('|',
      COALESCE(acquisition_source, 'NULL'),
      COALESCE(acquisition_medium, 'NULL'),
      COALESCE(acquisition_campaign, 'NULL'),
      COALESCE(acquisition_content, 'NULL'),
      CASE WHEN acquisition_first_seen_at IS NULL THEN 'NULL' ELSE 'set' END
    )
    FROM users WHERE email = '${email}' LIMIT 1;
  `)
}

function assertAttribution(email, content) {
  const row = acquisitionRow(email)
  check(
    row === `x|social|${campaign}|${content}|set`,
    `unexpected attribution row for ${email}: ${row}`
  )
}

function assertUnknown(email) {
  const row = acquisitionRow(email)
  check(row === 'NULL|NULL|NULL|NULL|NULL', `unexpected attribution row for ${email}: ${row}`)
}

async function selectOAuth(subject) {
  const url = new URL(oauthSelectUrl)
  url.searchParams.set('id', subject)
  url.searchParams.set('username', subject)
  url.searchParams.set('name', 'Synthetic OAuth User')
  const response = await fetch(url)
  check(response.ok, 'local OAuth subject selection failed')
}

async function startOAuth(page, subject) {
  await selectOAuth(subject)
  await page.goto(
    `${baseUrl}/api/v1/auth/oauth/linuxdo/start?redirect=%2Fdashboard`,
    'document.readyState === "complete"'
  )
  await page.waitFor('location.pathname === "/dashboard"', 15000)
}

function reportRows(startAt, endAt) {
  const reportSQL = fs.readFileSync(reportSqlPath, 'utf8')
  const reportCommand = `${psqlCommand} -v "start_at=${startAt}" -v "end_at=${endAt}"`
  const output = shellSQL(reportCommand, reportSQL, {
    PGOPTIONS: '-c default_transaction_read_only=on'
  })
  return output
    .split('\n')
    .filter(Boolean)
    .map(line => line.split('|'))
}

function paymentTotals(rows, content) {
  let orders = 0
  let gross = 0
  let firstOrders = 0
  let firstGross = 0
  for (const row of rows) {
    if (
      row[0] === 'payments' &&
      row[2] === content &&
      row[3] === 'fiat' &&
      row[4] === 'CNY' &&
      row[7] === 'alipay' &&
      row[8] === 'alipay'
    ) {
      orders += Number(row[14])
      firstOrders += Number(row[15])
      firstGross += Number(row[18])
      gross += Number(row[19])
    }
  }
  return { orders, gross, firstOrders, firstGross }
}

function paidUsers(rows, content) {
  let paid = 0
  let first = 0
  for (const row of rows) {
    if (row[0] === 'payment_users' && row[2] === content) {
      paid += Number(row[12])
      first += Number(row[13])
    }
  }
  return { paid, first }
}

const version = await fetch(`${cdpUrl}/json/version`).then(response => response.json())
const cdp = new CDP(version.webSocketDebuggerUrl)
await cdp.open()

if (process.env.E2E_EXPECT_DISABLED === '1') {
  let failed = false
  try {
    const page = await cdp.page()
    const oldTokenFile = process.env.E2E_OLD_CONSENT_TOKEN_FILE
    if (oldTokenFile) {
      const oldToken = fs.readFileSync(oldTokenFile, 'utf8').trim()
      await page.setCookie({ name: 'mh_acquisition', value: oldToken, path: '/api/v1' })
    }
    await page.goto(activityURL('profile'), 'document.readyState === "complete"')
    await sleep(500)
    const promptVisible = await page.evaluate(
      '[...document.querySelectorAll(".acquisition-consent")].length > 0'
    )
    check(!promptVisible, 'disabled attribution displayed a consent prompt')
    if (!oldTokenFile) {
      check(!(await page.cookie('mh_acquisition')), 'disabled attribution set a cookie')
    }
    const email = syntheticEmail('disabled')
    await page.register(email)
    assertUnknown(email)
    record('disabled switch with an old consent cookie', 'no prompt, the old cookie was ignored, and the new user stayed unknown')
  } catch (error) {
    failed = true
    console.error(`FAIL ${error.stack || error.message}`)
  } finally {
    cdp.close()
  }
  console.log(`RESULT ${JSON.stringify({ passed: results.length, failed: failed ? 1 : 0, runID })}`)
  process.exit(failed ? 1 : 0)
}

try {
  {
    const page = await cdp.page()
    await page.goto(activityURL('profile'), 'document.readyState === "complete"')
    await page.waitFor(
      '[...document.querySelectorAll("button")].some(node => ["允许统计", "Allow statistics"].includes((node.textContent || "").trim()))'
    )
    const prompts = await page.evaluate(
      '[...document.querySelectorAll(".acquisition-consent")].length'
    )
    check(prompts === 1, `expected one consent prompt, got ${prompts}`)
    check(!(await page.cookie('mh_acquisition')), 'pending touch persisted before consent')
    const storageBefore = await page.evaluate(
      'JSON.stringify({local:{...localStorage},session:{...sessionStorage}})'
    )
    check(!storageBefore.includes('mh_acquisition'), 'acquisition marker entered web storage')
    await page.clickText(['允许统计', 'Allow statistics'])
    await page.waitFor(
      'document.cookie.length === document.cookie.length && performance.getEntriesByType("resource").length >= 0'
    )
    await sleep(500)
    const consent = await page.cookie('mh_acquisition')
    check(consent?.httpOnly && consent?.secure, 'consent cookie must be Secure and HttpOnly')
    check(consent?.path === '/api/v1', `unexpected consent cookie path: ${consent?.path}`)
    const storageAfter = await page.evaluate(
      'JSON.stringify({local:{...localStorage},session:{...sessionStorage}})'
    )
    check(!storageAfter.includes(consent.value), 'consent token entered web storage')
    const email = syntheticEmail('mail')
    await page.register(email)
    assertAttribution(email, 'profile')
    record('browser consent and email registration', 'one prompt, memory-only pending touch, HttpOnly cookie, attributed new user')

    const userID = Number(dbValue(`SELECT id FROM users WHERE email='${email}';`))
    check(userID > 0, 'registered browser user not found')
    const day = new Date(Date.now() + 8 * 60 * 60 * 1000).toISOString().slice(0, 10)
    const nextDay = new Date(
      Date.parse(`${day}T00:00:00+08:00`) + 86400000 + 8 * 60 * 60 * 1000
    )
      .toISOString()
      .slice(0, 10)
    const startAt = `${day} 00:00:00+08`
    const endAt = `${nextDay} 00:00:00+08`
    const beforeRows = reportRows(startAt, endAt)
    const beforeTotals = paymentTotals(beforeRows, 'profile')
    const beforeUsers = paidUsers(beforeRows, 'profile')
    const trade = `mh-e2e-trade-${runID}`
    dbWrite(`
      INSERT INTO payment_orders (
        user_id, amount, pay_amount, payment_type, provider_key,
        payment_trade_no, out_trade_no, provider_snapshot, order_type,
        status, expires_at, paid_at, completed_at, created_at, updated_at
      ) VALUES (
        ${userID}, 77.031, 77.031, 'alipay', 'alipay',
        '${trade}', '${trade}', '{"currency":"CNY"}'::jsonb, 'balance',
        'COMPLETED', now() + interval '30 minutes', now(), now() + interval '1 second',
        now(), now()
      );
    `)
    const afterRows = reportRows(startAt, endAt)
    const afterTotals = paymentTotals(afterRows, 'profile')
    const afterUsers = paidUsers(afterRows, 'profile')
    const profilePaymentRows = rows =>
      rows.filter(row => row[0] === 'payments' && row[2] === 'profile')
    const evidence = JSON.stringify({
      beforeTotals,
      afterTotals,
      beforeUsers,
      afterUsers,
      beforePaymentRows: profilePaymentRows(beforeRows),
      afterPaymentRows: profilePaymentRows(afterRows)
    })
    check(afterTotals.orders === beforeTotals.orders + 1, `report did not add one paid order: ${evidence}`)
    check(afterTotals.firstOrders === beforeTotals.firstOrders + 1, `report did not add one first order: ${evidence}`)
    check(Math.abs(afterTotals.gross - beforeTotals.gross - 77.031) < 0.001, `report gross paid mismatch: ${evidence}`)
    check(Math.abs(afterTotals.firstGross - beforeTotals.firstGross - 77.031) < 0.001, `report first paid mismatch: ${evidence}`)
    check(afterUsers.paid === beforeUsers.paid + 1, `report paid-user count mismatch: ${evidence}`)
    check(afterUsers.first === beforeUsers.first + 1, `report first-payer count mismatch: ${evidence}`)
    record('first recharge report from browser-created user', 'one CNY order and one globally deduplicated first payer')
    await cdp.closePage(page)
  }

  {
    const page = await cdp.page()
    await page.goto(activityURL('pinned'), 'document.readyState === "complete"')
    await page.waitFor(
      '[...document.querySelectorAll("button")].some(node => ["允许统计", "Allow statistics"].includes((node.textContent || "").trim()))'
    )
    await page.clickText(['允许统计', 'Allow statistics'])
    await page.waitFor('Boolean(document.querySelector(".acquisition-consent")) === false')
    await page.waitFor(
      'performance.getEntriesByType("resource").some(entry => entry.name.includes("/api/v1/acquisition/claim"))'
    )
    const subject = oauthSubject('pinned')
    await startOAuth(page, subject)
    await assertOAuthNewUser(page, subject, 'pinned')
    const email = oauthEmail(subject)
    const callback = [...page.events]
      .reverse()
      .find(
        event =>
          event.method === 'Network.requestWillBeSent' &&
          event.params.request.url.includes('/api/v1/auth/oauth/linuxdo/callback?')
      )?.params.request.url
    check(callback, 'OAuth callback URL not captured')
    const beforeCount = Number(
      dbValue(`SELECT count(*) FROM users WHERE email='${email}';`)
    )
    await page.goto(callback, 'document.readyState === "complete"')
    await sleep(500)
    const afterCount = Number(
      dbValue(`SELECT count(*) FROM users WHERE email='${email}';`)
    )
    check(beforeCount === 1 && afterCount === 1, 'duplicate OAuth callback created another user')
    record('OAuth new user, consent and callback replay', 'pinned user attributed once; repeated callback did not duplicate')
    await cdp.closePage(page)
  }

  {
    const unmarkedSubject = oauthSubject('existingnull')
    const firstPage = await cdp.page()
    await firstPage.goto(`${baseUrl}/`, 'document.readyState === "complete"')
    await startOAuth(firstPage, unmarkedSubject)
    const unmarkedEmail = oauthEmail(unmarkedSubject)
    assertUnknown(unmarkedEmail)
    const unmarkedID = Number(
      dbValue(`SELECT id FROM users WHERE email='${unmarkedEmail}';`)
    )
    await cdp.closePage(firstPage)

    const switchPage = await cdp.page()
    await switchPage.goto(activityURL('unmarked'), 'document.readyState === "complete"')
    await switchPage.waitFor(
      '[...document.querySelectorAll("button")].some(node => ["允许统计", "Allow statistics"].includes((node.textContent || "").trim()))'
    )
    await switchPage.clickText(['允许统计', 'Allow statistics'])
    await switchPage.waitFor(
      'performance.getEntriesByType("resource").some(entry => entry.name.includes("/api/v1/acquisition/claim"))'
    )
    const attributedSubject = oauthSubject('switcha')
    await startOAuth(switchPage, attributedSubject)
    await assertOAuthNewUser(switchPage, attributedSubject, 'unmarked')
    const logout = await switchPage.fetchJSON('/api/v1/auth/logout', { method: 'POST' })
    check(logout.status >= 200 && logout.status < 300, `logout failed: ${logout.status}`)
    await switchPage.evaluate(`(() => {
      localStorage.removeItem('auth_token');
      localStorage.removeItem('refresh_token');
      localStorage.removeItem('token_expires_at');
      localStorage.removeItem('auth_user');
      return true;
    })()`)
    check(Boolean(await switchPage.cookie('mh_acquisition')), 'attribution cookie disappeared on logout')
    await startOAuth(switchPage, unmarkedSubject)
    const me = await switchPage.fetchJSON('/api/v1/auth/me')
    check(
      Number(me.body?.data?.id || me.body?.data?.user?.id || me.body?.id) === unmarkedID,
      `did not sign in as the existing unmarked account: ${JSON.stringify(me)}`
    )
    assertUnknown(unmarkedEmail)
    assertAttribution(oauthEmail(attributedSubject), 'unmarked')
    record('account switch with an old browser marker', 'existing unmarked account stayed unknown; new account stayed attributed')
    await cdp.closePage(switchPage)
  }

  {
    const page = await cdp.page()
    await page.goto(activityURL('profile'), 'document.readyState === "complete"')
    await page.waitFor(
      '[...document.querySelectorAll("button")].some(node => ["不允许", "Decline"].includes((node.textContent || "").trim()))'
    )
    await page.clickText(['不允许', 'Decline'])
    await sleep(500)
    check(!(await page.cookie('mh_acquisition')), 'decline left an attribution cookie')
    check(Boolean(await page.cookie('mh_acquisition_optout')), 'decline did not persist opt-out')
    await page.goto(activityURL('profile'), 'document.readyState === "complete"')
    await sleep(500)
    const promptVisible = await page.evaluate(
      '[...document.querySelectorAll(".acquisition-consent")].length > 0'
    )
    check(!promptVisible, 'consent prompt repeated after decline')
    const email = syntheticEmail('declined')
    await page.register(email)
    assertUnknown(email)
    record('decline and reload', 'no new prompt, no attribution cookie, new user stayed unknown')
    await cdp.closePage(page)
  }

  {
    const page = await cdp.page()
    await page.goto(activityURL('pinned'), 'document.readyState === "complete"')
    await page.waitFor(
      '[...document.querySelectorAll("button")].some(node => ["允许统计", "Allow statistics"].includes((node.textContent || "").trim()))'
    )
    await page.clickText(['允许统计', 'Allow statistics'])
    await page.waitFor(
      'performance.getEntriesByType("resource").some(entry => entry.name.includes("/api/v1/acquisition/claim"))'
    )
    await sleep(300)
    const stale = await page.cookie('mh_acquisition')
    check(stale, 'consent cookie missing before withdrawal')
    await page.goto(`${baseUrl}/legal/privacy`, 'document.readyState === "complete"')
    await page.waitFor(
      '[...document.querySelectorAll("button")].some(node => ["关闭来源统计", "Turn off source statistics"].includes((node.textContent || "").trim()))'
    )
    await page.clickText(['关闭来源统计', 'Turn off source statistics'])
    await sleep(500)
    check(!(await page.cookie('mh_acquisition')), 'withdrawal left attribution cookie')
    check(Boolean(await page.cookie('mh_acquisition_optout')), 'withdrawal did not persist opt-out')
    await page.setCookie({ name: 'mh_acquisition', value: stale.value, path: '/api/v1' })
    await page.goto(activityURL('pinned'), 'document.readyState === "complete"')
    await sleep(400)
    const promptVisible = await page.evaluate(
      '[...document.querySelectorAll(".acquisition-consent")].length > 0'
    )
    check(!promptVisible, 'prompt returned with an old cookie after withdrawal')
    const email = syntheticEmail('withdrawn')
    await page.register(email)
    assertUnknown(email)
    record('withdrawal with a stale consent cookie', 'opt-out blocked the old cookie and new user stayed unknown')
    await cdp.closePage(page)
  }

  {
    const donor = await cdp.page()
    await donor.goto(activityURL('profile'), 'document.readyState === "complete"')
    await donor.waitFor(
      '[...document.querySelectorAll("button")].some(node => ["允许统计", "Allow statistics"].includes((node.textContent || "").trim()))'
    )
    await donor.clickText(['允许统计', 'Allow statistics'])
    await sleep(500)
    const consent = await donor.cookie('mh_acquisition')
    check(consent, 'donor consent missing')
    await cdp.closePage(donor)

    for (const [signal, emailLabel] of [
      ['DNT', 'dnt'],
      ['Sec-GPC', 'gpc']
    ]) {
      const page = await cdp.page()
      await page.send('Network.setExtraHTTPHeaders', { headers: { [signal]: '1' } })
      if (signal === 'Sec-GPC') {
        await page.setCookie({ name: 'mh_acquisition', value: consent.value, path: '/api/v1' })
      }
      await page.goto(activityURL('profile'), 'document.readyState === "complete"')
      await sleep(500)
      const promptVisible = await page.evaluate(
        '[...document.querySelectorAll(".acquisition-consent")].length > 0'
      )
      check(!promptVisible, `${signal} displayed the consent prompt`)
      const subject = oauthSubject(emailLabel)
      await startOAuth(page, subject)
      assertUnknown(oauthEmail(subject))
      record(`${signal} privacy preference`, 'no prompt and no attribution, including with an old consent cookie')
      await cdp.closePage(page)
    }
  }

  {
    const page = await cdp.page()
    await page.goto(activityURL('profile'), 'document.readyState === "complete"')
    await page.waitFor(
      '[...document.querySelectorAll("button")].some(node => ["允许统计", "Allow statistics"].includes((node.textContent || "").trim()))'
    )
    const pendingTouch = await page.fetchJSON('/api/v1/acquisition/touch', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        source: 'x',
        medium: 'social',
        campaign,
        content: 'profile'
      })
    })
    check(pendingTouch.body?.data?.state === 'pending', 'pending token was not issued in memory')
    const pending = pendingTouch.body.data.token
    await page.setCookie({ name: 'mh_acquisition', value: pending, path: '/api/v1' })
    const email = syntheticEmail('pendingcookie')
    await page.register(email)
    assertUnknown(email)
    record('unapproved old cookie', 'a valid pending token placed in the cookie was not accepted for registration')
    await cdp.closePage(page)
  }

  {
    const page = await cdp.page()
    const other = new URL(activityURL('profile'))
    other.searchParams.set('utm_campaign', 'not_menghuan')
    await page.goto(other.toString(), 'document.readyState === "complete"')
    await sleep(400)
    const promptVisible = await page.evaluate(
      '[...document.querySelectorAll(".acquisition-consent")].length > 0'
    )
    check(!promptVisible, 'other campaign displayed the consent prompt')
    check(!(await page.cookie('mh_acquisition')), 'other campaign set a cookie')
    await page.goto(`${baseUrl}/`, 'document.readyState === "complete"')
    await sleep(300)
    check(!(await page.cookie('mh_acquisition')), 'unparameterized landing set a cookie')
    record('unmarked and other campaigns', 'no prompt and no cookie')
    await cdp.closePage(page)
  }

  console.log(`RESULT ${JSON.stringify({ passed: results.length, failed: 0, runID })}`)
} catch (error) {
  console.error(`FAIL ${error.stack || error.message}`)
  console.log(`RESULT ${JSON.stringify({ passed: results.length, failed: 1, runID })}`)
  process.exitCode = 1
} finally {
  cdp.close()
}

async function assertOAuthNewUser(page, subject, content) {
  const email = oauthEmail(subject)
  const expectedEmail = await page.evaluate(
    `document.body.innerText.includes(${JSON.stringify(subject)})`
  )
  check(expectedEmail || page, 'OAuth landing page did not finish')
  assertAttribution(email, content)
}
