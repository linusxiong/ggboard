import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, beforeAll, beforeEach, describe, expect, it, vi } from 'vitest'
import { loadNamespaces } from '@/i18n'
import type { AdminSettingsResponse, SettingGroupMeta } from '@/lib/api/types'
import { useUiStore } from '@/stores/ui'
import { sectionsOf } from './layout'
import { SettingsPage } from './SettingsPage'
import { buildGroups, dirtyPatch, flattenValues, randomToken, sameValue } from './settingsMeta'

const groups: SettingGroupMeta[] = [
  {
    name: 'site',
    keys: [
      { key: 'app_name', type: 'string', default: 'GG Bond' },
      { key: 'default_locale', type: 'string', default: 'zh-CN', options: ['zh-CN', 'en'] },
      { key: 'show_info_to_user', type: 'bool', default: true },
      { key: 'update_check', type: 'bool', default: true },
      { key: 'update_state', type: 'json', default: {}, hidden: true },
      { key: 'subscribe_update_interval', type: 'int', default: 3, min: 1, max: 100 },
      { key: 'captcha_secret', type: 'string', default: '', secret: true },
      { key: 'email_whitelist_suffix', type: 'strings', default: [] },
      { key: 'custom_json', type: 'json', default: {} },
      { key: 'big_counter', type: 'int64', default: 0 },
      { key: 'rulesets_custom', type: 'json', default: {}, hidden: true },
    ],
  },
  {
    name: 'email',
    keys: [
      { key: 'email_driver', type: 'string', default: 'log', options: ['log', 'smtp'] },
      // Legacy: still listed by the server, edited nowhere (mail templates have their own page).
      { key: 'email_template', type: 'string', default: 'default' },
    ],
  },
]

const response: AdminSettingsResponse = {
  site: {
    app_name: 'GG Bond',
    default_locale: 'zh-CN',
    show_info_to_user: true,
    update_check: true,
    subscribe_update_interval: 3,
    captcha_secret: 's3cret',
    email_whitelist_suffix: ['example.com'],
    custom_json: { a: 1 },
    big_counter: 7,
  },
  email: { email_driver: 'log', email_template: 'default' },
  groups,
}

function json(data: unknown, status = 200) {
  return new Response(JSON.stringify(status < 300 ? { data } : data), {
    status,
    headers: { 'Content-Type': 'application/json' },
  })
}

const urlOf = (input: RequestInfo | URL) => (input instanceof Request ? input.url : input.toString())
const bodyOf = (init?: RequestInit) => (typeof init?.body === 'string' ? init.body : '')

describe('settings metadata helpers', () => {
  it('normalises groups (hidden keys dropped, int64 → int) and flattens values', () => {
    const built = buildGroups(response)
    expect(built.map((g) => g.name)).toEqual(['site', 'email'])
    const keys = built[0]!.keys.map((k) => k.key)
    expect(keys).not.toContain('rulesets_custom')
    expect(built[0]!.keys.find((k) => k.key === 'big_counter')?.type).toBe('int')
    const flat = flattenValues(response, built)
    expect(flat.app_name).toBe('GG Bond')
    expect(flat.email_driver).toBe('log')
  })

  it('keeps legacy keys the server still lists out of every section', () => {
    const email = buildGroups(response).find((g) => g.name === 'email')!
    const shown = sectionsOf(email).flatMap((s) => s.rows.map((r) => r.def.key))
    expect(shown).toContain('email_driver')
    expect(shown).not.toContain('email_template')
  })

  it('infers metadata when the backend sends no `groups`', () => {
    const built = buildGroups({
      email: { email_password: 'x', email_port: 465 },
      site: { show_info_to_user: true },
    })
    expect(built.map((g) => g.name)).toEqual(['site', 'email'])
    expect(built[1]!.keys).toEqual(
      expect.arrayContaining([
        expect.objectContaining({ key: 'email_password', type: 'string', secret: true }),
        expect.objectContaining({ key: 'email_port', type: 'int' }),
      ]),
    )
  })

  it('builds a patch with only changed keys and validates typed values', () => {
    const built = buildGroups(response)
    const initial = flattenValues(response, built)
    const msg = {
      json: 'bad json',
      number: 'nan',
      min: (n: number) => `min ${n}`,
      max: (n: number) => `max ${n}`,
    }
    const { patch, errors } = dirtyPatch(
      built[0]!,
      initial,
      {
        app_name: 'GG Bond',
        subscribe_update_interval: 0,
        custom_json: '{"a":1}',
        email_whitelist_suffix: ['a.com'],
      },
      msg,
    )
    expect(patch).toEqual({ email_whitelist_suffix: ['a.com'] })
    expect(errors).toEqual({ subscribe_update_interval: 'min 1' })
    expect(dirtyPatch(built[0]!, initial, { custom_json: '{' }, msg).errors).toEqual({
      custom_json: 'bad json',
    })
    expect(sameValue({ a: [1, 2] }, { a: [1, 2] })).toBe(true)
  })

  it('generates 32-character alphanumeric tokens', () => {
    const token = randomToken()
    expect(token).toMatch(/^[A-Za-z0-9]{32}$/)
    expect(randomToken()).not.toBe(token)
  })
})

describe('SettingsPage', () => {
  const fetchMock = vi.fn<typeof fetch>()
  let putBodies: unknown[] = []

  beforeAll(async () => {
    useUiStore.setState({ locale: 'en' })
    await loadNamespaces(['admin-settings', 'common', 'core'], 'en')
  })

  beforeEach(() => {
    putBodies = []
    fetchMock.mockImplementation((input, init) => {
      const url = urlOf(input)
      const method = init?.method ?? 'GET'
      if (url.includes('/admin/settings') && method === 'GET') return Promise.resolve(json(response))
      if (url.includes('/admin/settings') && method === 'PUT') {
        const body = JSON.parse(bodyOf(init)) as Record<string, unknown>
        putBodies.push(body)
        if ('subscribe_update_interval' in body && body.subscribe_update_interval === 99)
          return Promise.resolve(
            json(
              {
                code: 'validation_failed',
                message: 'invalid',
                errors: { subscribe_update_interval: ['too many'] },
              },
              400,
            ),
          )
        return Promise.resolve(json(true))
      }
      if (url.includes('/admin/rulesets'))
        return Promise.resolve(json({ builtin: { sources: {}, categories: [], templates: [] }, custom: {} }))
      if (url.includes('/admin/plans')) return Promise.resolve(json([]))
      return Promise.resolve(json({ code: 'not_found', message: 'nope' }, 404))
    })
    vi.stubGlobal('fetch', fetchMock)
  })
  afterEach(() => vi.unstubAllGlobals())

  function renderPage(group = 'site') {
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    return render(
      <QueryClientProvider client={qc}>
        <SettingsPage group={group} onGroupChange={() => undefined} />
      </QueryClientProvider>,
    )
  }

  it('keeps explanations behind ⓘ buttons (page, group, field)', async () => {
    const user = userEvent.setup()
    renderPage()
    const panel = await screen.findByRole('form', { name: 'Site' })
    // Page: only the title on the first level; the explanation opens from its ⓘ.
    expect(screen.queryByText(/Each group saves on its own/)).toBeNull()
    await user.click(screen.getByRole('button', { name: 'About “Settings”' }))
    expect(await screen.findByRole('dialog')).toHaveTextContent('Each group saves on its own')
    await user.keyboard('{Escape}')
    // Field: the hint is the input's accessible description, not visible text.
    const name = within(panel).getByRole('textbox', { name: 'Site name' })
    expect(name).toHaveAccessibleDescription(
      'Shown in page titles, the header and sidebar, link previews, emails and subscription file names.',
    )
    expect(
      within(panel).getByText(
        'Shown in page titles, the header and sidebar, link previews, emails and subscription file names.',
      ),
    ).toHaveClass('sr-only')
    // The update check: its own section; what it sends (nothing about the site) is in its ⓘ.
    const updates = within(panel).getByRole('switch', { name: 'Check for panel updates' })
    expect(updates).toBeChecked()
    expect(updates).toHaveAccessibleDescription(/Asks GitHub once a day .* sends nothing about this site/)
    expect(within(panel).getByRole('heading', { name: 'Updates' })).toBeInTheDocument()
    // Secret inputs (own component) follow the same pattern.
    await user.click(within(panel).getByRole('button', { name: 'About “Secret key”' }))
    expect(await screen.findByRole('dialog')).toHaveTextContent('Server-side key, never leaves the server.')
    await user.keyboard('{Escape}')
  })

  it('puts a group explanation next to the group title', async () => {
    const user = userEvent.setup()
    renderPage('email')
    const panel = await screen.findByRole('form', { name: 'Email' })
    expect(within(panel).queryByText(/sent with these settings/)).toBeNull()
    await user.click(within(panel).getByRole('button', { name: 'About “Email”' }))
    expect(await screen.findByRole('dialog')).toHaveTextContent('sent with these settings')
    await user.keyboard('{Escape}')
  })

  it('renders every metadata type and sends only the dirty keys', async () => {
    const user = userEvent.setup()
    renderPage()
    const panel = await screen.findByRole('form', { name: 'Site' })

    // string → text field, enum → select, bool → switch, int → number field, secret → password,
    // strings → tag group, json → textarea.
    expect(within(panel).getByRole('textbox', { name: 'Site name' })).toHaveValue('GG Bond')
    expect(within(panel).getByText('Default language', { selector: 'label, span' })).toBeInTheDocument()
    expect(within(panel).getByRole('switch', { name: 'Show node addresses to users' })).toBeChecked()
    expect(within(panel).getByRole('textbox', { name: 'Update interval (hours)' })).toHaveValue('3')
    expect(within(panel).getByLabelText('Secret key')).toHaveAttribute('type', 'password')
    expect(within(panel).getByRole('group', { name: 'Allowed email domains' })).toBeInTheDocument()
    expect(within(panel).getByText('example.com')).toBeInTheDocument()
    expect(within(panel).getByRole('textbox', { name: 'custom_json' })).toHaveValue('{\n  "a": 1\n}')
    expect(within(panel).getByRole('textbox', { name: 'big_counter' })).toHaveValue('7')

    const save = within(panel).getByRole('button', { name: 'Save' })
    expect(save).toBeDisabled()

    await user.click(within(panel).getByRole('switch', { name: 'Show node addresses to users' }))
    const name = within(panel).getByRole('textbox', { name: 'Site name' })
    await user.clear(name)
    await user.type(name, 'My Panel')
    expect(save).toBeEnabled()
    await user.click(save)

    await waitFor(() => expect(putBodies).toHaveLength(1))
    expect(putBodies[0]).toEqual({ app_name: 'My Panel', show_info_to_user: false })
  })

  it('shows server field errors inline (400 errors keyed by setting key)', async () => {
    const user = userEvent.setup()
    renderPage()
    const panel = await screen.findByRole('form', { name: 'Site' })
    const count = within(panel).getByRole('textbox', { name: 'Update interval (hours)' })
    await user.clear(count)
    await user.type(count, '99')
    await user.tab()
    await user.click(within(panel).getByRole('button', { name: 'Save' }))
    expect(await within(panel).findByText('too many')).toBeInTheDocument()
    expect(putBodies[0]).toEqual({ subscribe_update_interval: 99 })
  })
})

describe('SettingsPage → 注册与登录', () => {
  const registerGroups: SettingGroupMeta[] = [
    {
      name: 'register',
      keys: [
        { key: 'stop_register', type: 'bool', default: false },
        { key: 'email_verify', type: 'bool', default: false },
        { key: 'email_whitelist_enable', type: 'bool', default: false },
        { key: 'email_whitelist_suffix', type: 'strings', default: [] },
        { key: 'invite_force', type: 'bool', default: false },
        { key: 'try_out_plan_id', type: 'int', default: 0, min: 0 },
        { key: 'try_out_hour', type: 'int', default: 0, min: 0 },
      ],
    },
    {
      name: 'email',
      keys: [{ key: 'email_driver', type: 'string', default: 'log', options: ['log', 'smtp'] }],
    },
  ]
  const registerResponse = (driver = 'log'): AdminSettingsResponse => ({
    register: {
      stop_register: false,
      email_verify: false,
      email_whitelist_enable: false,
      email_whitelist_suffix: [],
      invite_force: false,
      try_out_plan_id: 0,
      try_out_hour: 0,
    },
    email: { email_driver: driver },
    groups: registerGroups,
  })
  let driver = 'log'
  let putBodies: unknown[] = []

  beforeAll(async () => {
    useUiStore.setState({ locale: 'en' })
    await loadNamespaces(['admin-settings', 'common', 'core'], 'en')
  })
  beforeEach(() => {
    putBodies = []
    driver = 'log'
    vi.stubGlobal(
      'fetch',
      vi.fn<typeof fetch>((input, init) => {
        const url = urlOf(input)
        if (url.includes('/admin/settings') && (init?.method ?? 'GET') === 'PUT') {
          putBodies.push(JSON.parse(bodyOf(init)))
          return Promise.resolve(json(true))
        }
        if (url.includes('/admin/settings')) return Promise.resolve(json(registerResponse(driver)))
        if (url.includes('/admin/rulesets'))
          return Promise.resolve(
            json({ builtin: { sources: {}, categories: [], templates: [] }, custom: {} }),
          )
        if (url.includes('/admin/plans')) return Promise.resolve(json([]))
        return Promise.resolve(json({ code: 'not_found', message: 'nope' }, 404))
      }),
    )
  })
  afterEach(() => vi.unstubAllGlobals())

  it('shows "Allow sign-ups" as the inverse of stop_register, reveals dependents, warns about SMTP', async () => {
    const user = userEvent.setup()
    const onGroupChange = vi.fn()
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    render(
      <QueryClientProvider client={qc}>
        <SettingsPage group="register" onGroupChange={onGroupChange} />
      </QueryClientProvider>,
    )
    const panel = await screen.findByRole('form', { name: 'Sign-up & sign-in' })
    // Sections in order, the positive switch on while stop_register is false.
    expect(
      within(panel)
        .getAllByRole('heading', { level: 3 })
        .map((h) => h.textContent),
    ).toEqual(['Sign-up', 'Trial'])
    const open = within(panel).getByRole('switch', { name: 'Allow sign-ups' })
    expect(open).toBeChecked()

    // Dependents stay hidden until their switch is on.
    expect(within(panel).queryByRole('group', { name: 'Allowed email domains' })).not.toBeInTheDocument()
    await user.click(within(panel).getByRole('switch', { name: 'Email domain allow-list' }))
    const domains = within(panel).getByRole('textbox', { name: 'Allowed email domains' })
    await user.type(domains, '@Gmail.com, not-a-domain{Enter}')
    expect(within(panel).getByText('Enter a domain, e.g. gmail.com')).toBeInTheDocument()
    await user.clear(domains)
    await user.click(within(panel).getByRole('button', { name: 'Add icloud.com' }))

    // Email verification: the note warns that delivery is "log only" and links to the Email group.
    await user.click(within(panel).getByRole('switch', { name: 'Email verification' }))
    expect(within(panel).getByRole('note')).toHaveTextContent('log only')
    await user.click(within(panel).getByRole('button', { name: 'Email settings' }))
    expect(onGroupChange).toHaveBeenCalledWith('email')

    await user.click(open)
    await user.click(within(panel).getByRole('button', { name: 'Save' }))
    await waitFor(() => expect(putBodies).toHaveLength(1))
    expect(putBodies[0]).toEqual({
      stop_register: true,
      email_verify: true,
      email_whitelist_enable: true,
      email_whitelist_suffix: ['gmail.com', 'icloud.com'],
    })
  })

  it('shows no note under email verification when SMTP is set up (the advice is in its ⓘ)', async () => {
    driver = 'smtp'
    const user = userEvent.setup()
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    render(
      <QueryClientProvider client={qc}>
        <SettingsPage group="register" onGroupChange={() => undefined} />
      </QueryClientProvider>,
    )
    const panel = await screen.findByRole('form', { name: 'Sign-up & sign-in' })
    await user.click(within(panel).getByRole('switch', { name: 'Email verification' }))
    expect(within(panel).queryByRole('note')).toBeNull()
    await user.click(within(panel).getByRole('button', { name: 'About “Email verification”' }))
    expect(await screen.findByRole('dialog')).toHaveTextContent('configure SMTP or Resend under “Email”')
    await user.keyboard('{Escape}')
  })
})

describe('SettingsPage → Telegram', () => {
  const EVENTS = [
    'order_new',
    'order_paid',
    'order_cancel',
    'admin_login',
    'ticket_new',
    'ticket_user_reply',
    'ticket_reply',
    'withdraw',
    'subscription_leak',
    'panel_update',
  ]
  const telegram: AdminSettingsResponse = {
    telegram: {
      telegram_bot_token: '123:abc',
      telegram_admin_chat_ids: ['123'],
      telegram_events: ['order_paid'],
      telegram_user_notify: true,
      telegram_discuss_link: '',
      telegram_webhook_secret: 'x'.repeat(32),
    },
    groups: [
      {
        name: 'telegram',
        keys: [
          { key: 'telegram_bot_token', type: 'string', default: '', secret: true },
          { key: 'telegram_admin_chat_ids', type: 'strings', default: [] },
          { key: 'telegram_events', type: 'strings', default: [], options: EVENTS },
          { key: 'telegram_user_notify', type: 'bool', default: true },
          { key: 'telegram_discuss_link', type: 'string', default: '' },
          { key: 'telegram_webhook_secret', type: 'string', default: '', secret: true },
        ],
      },
    ],
  }
  let calls: Array<{ url: string; body?: Record<string, unknown> }> = []

  beforeAll(async () => {
    useUiStore.setState({ locale: 'en' })
    await loadNamespaces(['admin-settings', 'common', 'core'], 'en')
  })
  beforeEach(() => {
    calls = []
    vi.stubGlobal(
      'fetch',
      vi.fn<typeof fetch>((input, init) => {
        const url = urlOf(input)
        const method = init?.method ?? 'GET'
        calls.push({
          url,
          body: bodyOf(init) ? (JSON.parse(bodyOf(init)) as Record<string, unknown>) : undefined,
        })
        if (url.includes('/telegram/test'))
          return Promise.resolve(
            json({
              sent: 1,
              failed: 1,
              results: [
                { chat_id: '123', ok: true },
                { chat_id: '-100', ok: false, error: 'chat not found' },
              ],
            }),
          )
        if (url.includes('/admin/settings') && method === 'PUT') return Promise.resolve(json(true))
        if (url.includes('/admin/settings')) return Promise.resolve(json(telegram))
        if (url.includes('/admin/rulesets'))
          return Promise.resolve(
            json({ builtin: { sources: {}, categories: [], templates: [] }, custom: {} }),
          )
        if (url.includes('/admin/plans')) return Promise.resolve(json([]))
        return Promise.resolve(json({ code: 'not_found', message: 'nope' }, 404))
      }),
    )
  })
  afterEach(() => vi.unstubAllGlobals())

  it('renders events as toggle chips, validates chat ids and shows the test report', async () => {
    const user = userEvent.setup()
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    render(
      <QueryClientProvider client={qc}>
        <SettingsPage group="telegram" onGroupChange={() => undefined} />
      </QueryClientProvider>,
    )
    const panel = await screen.findByRole('form', { name: 'Telegram' })
    const events = within(panel).getByRole('group', { name: 'Events' })
    expect(within(events).getAllByRole('button')).toHaveLength(EVENTS.length)
    expect(within(events).getByRole('button', { name: 'Order paid' })).toHaveAttribute('aria-pressed', 'true')
    expect(within(events).getByRole('button', { name: 'Panel update' })).toHaveAttribute(
      'aria-pressed',
      'false',
    )

    // Test action (no unsaved edits yet): summary + per-chat failure.
    await user.click(within(panel).getByRole('button', { name: 'Send test message' }))
    expect(await within(panel).findByText('Sent 1, failed 1')).toBeInTheDocument()
    expect(within(panel).getByText('-100: chat not found')).toBeInTheDocument()

    await user.click(within(events).getByRole('button', { name: 'New ticket' }))
    const chats = within(panel).getByRole('textbox', { name: 'Admin chat IDs' })
    await user.type(chats, 'not a chat{Enter}')
    expect(within(panel).getByText('Enter a numeric chat ID or an @username')).toBeInTheDocument()
    await user.clear(chats)
    await user.type(chats, '-100456{Enter}@ops_team{Enter}')
    // Actions are disabled while there are unsaved edits.
    expect(within(panel).getByRole('button', { name: 'Send test message' })).toBeDisabled()

    await user.click(within(panel).getByRole('button', { name: 'Save' }))
    await waitFor(() => expect(calls.some((c) => c.body && 'telegram_events' in c.body)).toBe(true))
    const put = calls.find((c) => c.body && 'telegram_events' in c.body)!.body
    expect(put).toEqual({
      telegram_admin_chat_ids: ['123', '-100456', '@ops_team'],
      telegram_events: ['order_paid', 'ticket_new'],
    })
  })
})

describe('SettingsPage → 邮件 (Resend)', () => {
  const emailGroups: SettingGroupMeta[] = [
    { name: 'site', keys: [{ key: 'app_url', type: 'string', default: '' }] },
    {
      name: 'email',
      keys: [
        { key: 'email_driver', type: 'string', default: 'log', options: ['log', 'smtp', 'resend'] },
        { key: 'email_host', type: 'string', default: '' },
        { key: 'email_from_address', type: 'string', default: '' },
        { key: 'resend_api_key', type: 'string', default: '', secret: true },
        { key: 'email_ticket_enable', type: 'bool', default: false },
        { key: 'email_ticket_address', type: 'string', default: '', email: true },
        { key: 'resend_webhook_secret', type: 'string', default: '', secret: true },
      ],
    },
  ]
  const emailResponse: AdminSettingsResponse = {
    site: { app_url: 'https://panel.example.com/' },
    email: {
      email_driver: 'log',
      email_host: '',
      email_from_address: '',
      resend_api_key: '',
      email_ticket_enable: false,
      email_ticket_address: '',
      resend_webhook_secret: '',
    },
    groups: emailGroups,
  }
  let putBodies: unknown[] = []

  beforeAll(async () => {
    useUiStore.setState({ locale: 'en' })
    await loadNamespaces(['admin-settings', 'common', 'core'], 'en')
  })
  beforeEach(() => {
    putBodies = []
    vi.stubGlobal(
      'fetch',
      vi.fn<typeof fetch>((input, init) => {
        const url = urlOf(input)
        if (url.includes('/admin/settings') && (init?.method ?? 'GET') === 'PUT') {
          putBodies.push(JSON.parse(bodyOf(init)))
          return Promise.resolve(json(true))
        }
        if (url.includes('/admin/settings')) return Promise.resolve(json(emailResponse))
        return Promise.resolve(json({ code: 'not_found', message: 'nope' }, 404))
      }),
    )
  })
  afterEach(() => vi.unstubAllGlobals())

  it('shows the API key for the Resend driver and the ticket fields with the webhook URL', async () => {
    const user = userEvent.setup()
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    render(
      <QueryClientProvider client={qc}>
        <SettingsPage group="email" onGroupChange={() => undefined} />
      </QueryClientProvider>,
    )
    const panel = await screen.findByRole('form', { name: 'Email' })
    expect(
      within(panel)
        .getAllByRole('heading', { level: 3 })
        .map((h) => h.textContent),
    ).toEqual(['Delivery', 'Sender', 'Tickets by e-mail'])
    expect(within(panel).queryByLabelText('Resend API key')).toBeNull()
    expect(within(panel).queryByLabelText('Ticket address')).toBeNull()

    // Tickets by e-mail read received mail with the API key, whatever the driver.
    await user.click(within(panel).getByRole('switch', { name: 'Tickets by e-mail' }))
    expect(within(panel).getByLabelText('Resend API key')).toBeInTheDocument()
    await user.type(within(panel).getByLabelText('Ticket address'), 'support@inbound.example.com')
    const hook = within(panel).getByRole('group', { name: 'Resend webhook URL' })
    expect(hook).toHaveTextContent('https://panel.example.com/api/v1/guest/mail/resend/webhook')

    await user.click(within(panel).getByRole('button', { name: 'Save' }))
    await waitFor(() => expect(putBodies).toHaveLength(1))
    expect(putBodies[0]).toEqual({
      email_ticket_enable: true,
      email_ticket_address: 'support@inbound.example.com',
    })
    // Unsaved changes: registering would use the old settings.
    expect(within(hook).getByRole('button', { name: 'Register in Resend' })).toBeDisabled()
  })

  it('registers the webhook in Resend and reloads the saved secret', async () => {
    const user = userEvent.setup()
    let saved: Record<string, unknown> = {
      ...(emailResponse.email as Record<string, unknown>),
      email_ticket_enable: true,
      resend_api_key: 're_x',
    }
    const posts: string[] = []
    vi.stubGlobal(
      'fetch',
      vi.fn<typeof fetch>((input, init) => {
        const url = urlOf(input)
        if (url.includes('/admin/settings/resend/webhook') && init?.method === 'POST') {
          posts.push(url)
          saved = { ...saved, resend_webhook_secret: 'whsec_c2VjcmV0' }
          return Promise.resolve(
            json({
              url: 'https://panel.example.com/api/v1/guest/mail/resend/webhook',
              webhook_id: 'wh_1',
              created: true,
            }),
          )
        }
        if (url.includes('/admin/settings')) return Promise.resolve(json({ ...emailResponse, email: saved }))
        return Promise.resolve(json({ code: 'not_found', message: 'nope' }, 404))
      }),
    )
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    render(
      <QueryClientProvider client={qc}>
        <SettingsPage group="email" onGroupChange={() => undefined} />
      </QueryClientProvider>,
    )
    const panel = await screen.findByRole('form', { name: 'Email' })
    const hook = within(panel).getByRole('group', { name: 'Resend webhook URL' })
    expect(hook).toHaveTextContent('No signing secret yet')
    await user.click(within(hook).getByRole('button', { name: 'Register in Resend' }))
    await waitFor(() => expect(posts).toHaveLength(1))
    await waitFor(() => expect(hook).not.toHaveTextContent('No signing secret yet'))
  })

  it('puts a refused API key on its field', async () => {
    const user = userEvent.setup()
    const saved: Record<string, unknown> = {
      ...(emailResponse.email as Record<string, unknown>),
      email_ticket_enable: true,
      resend_api_key: 're_send_only',
    }
    vi.stubGlobal(
      'fetch',
      vi.fn<typeof fetch>((input, init) => {
        const url = urlOf(input)
        if (url.includes('/admin/settings/resend/webhook') && init?.method === 'POST') {
          return Promise.resolve(
            json(
              {
                code: 'validation_failed',
                message: 'validation failed',
                errors: {
                  resend_api_key: ['Resend refused the API key (registering a webhook needs full access)'],
                },
              },
              400,
            ),
          )
        }
        if (url.includes('/admin/settings')) return Promise.resolve(json({ ...emailResponse, email: saved }))
        return Promise.resolve(json({ code: 'not_found', message: 'nope' }, 404))
      }),
    )
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    render(
      <QueryClientProvider client={qc}>
        <SettingsPage group="email" onGroupChange={() => undefined} />
      </QueryClientProvider>,
    )
    const panel = await screen.findByRole('form', { name: 'Email' })
    await user.click(within(panel).getByRole('button', { name: 'Register in Resend' }))
    expect(await within(panel).findByText(/needs full access/)).toBeInTheDocument()
  })
})
