/** `/admin/faq` in the real route tree (guard, leave prompt, navigation) with a mocked API. */
import { fireEvent, screen, waitFor, within } from '@testing-library/react'
import userEvent, { type UserEvent } from '@testing-library/user-event'
import { afterEach, beforeAll, beforeEach, describe, expect, it } from 'vitest'
import { type Dict, loadNamespaces } from '@/i18n'
import type { LandingContent, LandingFaq, LandingSection, Locale, User } from '@/lib/api/types'
import { type Handler, mockApi, renderApp, reply, resetApp, testUser } from '@/test/app'
import { readBuiltIn } from '../settings/appearance/builtIn'
import { LANDING_SECTIONS, MAX_FAQ } from '../settings/appearance/model'
import { faqPatch, toStored, withFaqShown } from './model'

const admin: User = { ...testUser, is_admin: true, is_staff: false }
const staff: User = { ...testUser, is_admin: false, is_staff: true }

let builtIn: Record<Locale, LandingFaq[]>
/** What the fake server holds, what it was sent and how it answers. */
let stored: { landing_content: Partial<Record<Locale, LandingContent>>; landing_sections: LandingSection[] }
let puts: unknown[]
let answer: Handler

beforeAll(async () => {
  // jsdom has no Web Animations; the tab list asks for them.
  if (!('getAnimations' in Element.prototype))
    Object.defineProperty(Element.prototype, 'getAnimations', { value: () => [], configurable: true })
  const [zh, en] = await Promise.all([import('@/i18n/zh-CN/landing.json'), import('@/i18n/en/landing.json')])
  const faqOf = (module: { default: unknown }) => readBuiltIn(module.default as Dict).faq
  builtIn = { 'zh-CN': faqOf(zh), en: faqOf(en) }
  await loadNamespaces(['admin-settings', 'common', 'core', 'nav'], 'zh-CN')
})
beforeEach(() => {
  stored = { landing_content: {}, landing_sections: [...LANDING_SECTIONS] }
  puts = []
  answer = () => true
})
afterEach(resetApp)

function openApp(user: User) {
  mockApi(
    {
      'GET /admin/settings': () => ({ site: { app_name: 'Acme' }, appearance: { ...stored }, groups: [] }),
      'PUT /admin/settings': async (req) => {
        puts.push(req.body)
        const result = await answer(req)
        if (result === true) stored = { ...stored, ...(req.body as Partial<typeof stored>) }
        return result
      },
    },
    user,
  )
  return renderApp('/admin/faq', user)
}

async function openPage() {
  const { router } = openApp(admin)
  const form = within(await screen.findByRole('form', { name: '常见问题' }, { timeout: 15_000 }))
  return { form, router, user: userEvent.setup() }
}
type Form = Awaited<ReturnType<typeof openPage>>['form']

const valuesOf = (form: Form, name: string) =>
  form.getAllByRole('textbox', { name }).map((el) => (el as HTMLInputElement).value)
const rowsOf = (form: Form): LandingFaq[] => {
  const answers = valuesOf(form, '回答')
  return valuesOf(form, '问题').map((q, i) => ({ q, a: answers[i]! }))
}
const save = (form: Form) => form.getByRole('button', { name: '保存' })
/** Replaces the text by pasting: typing every key is slow in jsdom. */
async function fill(user: UserEvent, field: HTMLElement, text: string) {
  await user.clear(field)
  await user.click(field)
  await user.paste(text)
}

describe('questions of the home page', { timeout: 30_000 }, () => {
  it('shows the built-in questions as rows and stores nothing while they are unchanged', async () => {
    const { form, user } = await openPage()
    expect(rowsOf(form)).toEqual(builtIn['zh-CN'])
    expect(form.getByText('内置内容')).toBeInTheDocument()
    expect(form.queryByRole('button', { name: '恢复内置内容' })).toBeNull()
    expect(save(form)).toBeDisabled()

    // Changed and changed back, plus a row nobody filled in: still the built-in list.
    const first = form.getAllByRole('textbox', { name: '问题' })[0]!
    await fill(user, first, '改过')
    expect(save(form)).toBeEnabled()
    expect(form.getByText('自己的内容')).toBeInTheDocument()
    await fill(user, first, builtIn['zh-CN'][0]!.q)
    await user.click(form.getByRole('button', { name: '添加问题' }))
    expect(rowsOf(form)).toHaveLength(builtIn['zh-CN'].length + 1)
    expect(save(form)).toBeDisabled()

    // Saving something else does not store it either.
    await user.click(form.getByRole('switch', { name: '在首页显示' }))
    await user.click(save(form))
    await waitFor(() => expect(puts).toHaveLength(1))
    expect(puts[0]).toEqual({ landing_sections: LANDING_SECTIONS.filter((s) => s !== 'faq') })
    await waitFor(() => expect(save(form)).toBeDisabled())
    expect(rowsOf(form)).toEqual(builtIn['zh-CN'])
  })

  it('saves the edited language and leaves every other text as it is on the server by then', async () => {
    stored.landing_content = {
      'zh-CN': { title: '你好', features: [{ icon: 'bolt', title: '快', body: '' }] },
      en: { subtitle: 'Old', faq: [{ q: 'Why?', a: 'Because.' }] },
    }
    const { form, user } = await openPage()
    await fill(user, form.getAllByRole('textbox', { name: '回答' })[1]!, '最多三台。 ')
    await user.click(form.getByRole('button', { name: '添加问题' }))
    expect(form.getAllByRole('textbox', { name: '问题' }).at(-1)).toHaveFocus()
    await user.paste('怎么退款？')
    await fill(user, form.getAllByRole('textbox', { name: '回答' }).at(-1)!, '提交工单。')

    // Saved on the settings page in the meantime.
    stored.landing_content = {
      'zh-CN': { ...stored.landing_content['zh-CN'], title: '新标题' },
      en: { subtitle: 'New', faq: [{ q: 'How?', a: 'Like this.' }] },
    }
    await user.click(save(form))
    const own = [...builtIn['zh-CN'], { q: '怎么退款？', a: '提交工单。' }]
    own[1] = { ...own[1]!, a: '最多三台。' }
    await waitFor(() =>
      expect(puts).toEqual([
        {
          landing_content: {
            'zh-CN': { title: '新标题', features: [{ icon: 'bolt', title: '快', body: '' }], faq: own },
            en: { subtitle: 'New', faq: [{ q: 'How?', a: 'Like this.' }] },
          },
        },
      ]),
    )
    await waitFor(() => expect(save(form)).toBeDisabled())
    expect(rowsOf(form)).toEqual(own)
    await user.click(form.getByRole('tab', { name: 'English' }))
    expect(rowsOf(form)).toEqual([{ q: 'How?', a: 'Like this.' }])
  })

  it('moves and deletes questions', async () => {
    const { form, user } = await openPage()
    const [first, second, ...rest] = builtIn['zh-CN']
    await user.click(form.getByRole('button', { name: '下移“问题 1”' }))
    await user.click(form.getByRole('button', { name: '删除“问题 1”' }))
    expect(rowsOf(form)).toEqual([first, ...rest])
    expect(rowsOf(form)).not.toContainEqual(second)
    await user.click(save(form))
    await waitFor(() => expect(puts).toEqual([{ landing_content: { 'zh-CN': { faq: [first, ...rest] } } }]))
  })

  it('stops at the limit and says what an empty list means', async () => {
    stored.landing_content = { 'zh-CN': { faq: Array.from({ length: MAX_FAQ }, () => ({ q: 'q', a: 'a' })) } }
    const { form, user } = await openPage()
    expect(form.getByRole('button', { name: '添加问题' })).toBeDisabled()
    for (let i = 0; i < MAX_FAQ; i++) fireEvent.click(form.getByRole('button', { name: '删除“问题 1”' }))
    expect(form.getByText('没有问题时，首页显示内置内容。')).toBeInTheDocument()
    await user.click(save(form))
    await waitFor(() => expect(puts).toEqual([{ landing_content: {} }]))
    await waitFor(() => expect(rowsOf(form)).toEqual(builtIn['zh-CN']))
  })

  it('goes back to the built-in questions, asking only when own ones would be lost', async () => {
    stored.landing_content = { 'zh-CN': { title: '你好', faq: [{ q: '一', a: '二' }] } }
    const { form, user } = await openPage()
    const restore = () => user.click(form.getByRole('button', { name: '恢复内置内容' }))
    await restore()
    let dialog = within(await screen.findByRole('alertdialog'))
    await user.click(dialog.getByRole('button', { name: '取消' }))
    expect(rowsOf(form)).toEqual([{ q: '一', a: '二' }])
    await waitFor(() => expect(screen.queryByRole('alertdialog')).toBeNull())
    await restore()
    dialog = within(await screen.findByRole('alertdialog'))
    await user.click(dialog.getByRole('button', { name: '恢复' }))
    await waitFor(() => expect(rowsOf(form)).toEqual(builtIn['zh-CN']))
    await waitFor(() => expect(screen.queryByRole('alertdialog')).toBeNull())
    // The button is gone; the focus is beside it.
    await waitFor(() => expect(form.getByText('内置内容')).toHaveFocus())
    await user.click(save(form))
    await waitFor(() => expect(puts).toEqual([{ landing_content: { 'zh-CN': { title: '你好' } } }]))

    // Nothing of one's own is left: no question asked.
    await user.click(form.getByRole('tab', { name: 'English' }))
    for (const _ of builtIn.en) fireEvent.click(form.getByRole('button', { name: '删除“问题 1”' }))
    await restore()
    expect(screen.queryByRole('alertdialog')).toBeNull()
    expect(rowsOf(form)).toEqual(builtIn.en)
  })

  it('asks for both texts of a question before saving', async () => {
    const { form, user } = await openPage()
    await user.click(form.getByRole('button', { name: '添加问题' }))
    await user.paste('只有问题')
    await user.click(save(form))
    const last = form.getAllByRole('textbox', { name: '回答' }).at(-1)!
    await waitFor(() => expect(last).toHaveFocus())
    expect(last).toBeInvalid()
    expect(puts).toEqual([])
    await user.paste('也有回答')
    expect(last).toBeValid()
  })

  it('shows server problems at their inputs, in the right language', async () => {
    answer = () =>
      reply(400, {
        code: 'validation_failed',
        message: 'invalid',
        errors: {
          'landing_content.en.faq.1.a': ['too long'],
          'landing_content.en.title': ['no'],
        },
      })
    const { form, user } = await openPage()
    await user.click(form.getByRole('tab', { name: 'English' }))
    await fill(user, form.getAllByRole('textbox', { name: '回答' })[1]!, 'Three.')
    await user.click(form.getByRole('tab', { name: '简体中文' }))
    await user.keyboard('{Control>}s{/Control}')

    await waitFor(() =>
      expect(form.getByRole('tab', { name: 'English（有错误）' })).toHaveAttribute('aria-selected', 'true'),
    )
    const field = form.getAllByRole('textbox', { name: '回答' })[1]!
    expect(field).toHaveAccessibleDescription('too long')
    await waitFor(() => expect(field).toHaveFocus())
    expect(form.getByText('landing_content.en.title: no')).toBeInTheDocument()
    // Nothing is lost, and editing the text clears its message only.
    expect(field).toHaveValue('Three.')
    await fill(user, field, 'Two.')
    expect(form.queryByText('too long')).toBeNull()
    expect(form.getByText('landing_content.en.title: no')).toBeInTheDocument()
  })

  it('keeps what is edited while a save is running', async () => {
    let finish = (_: true) => {}
    answer = () => new Promise<true>((resolve) => (finish = resolve))
    const { form, user } = await openPage()
    const q = () => form.getAllByRole('textbox', { name: '问题' })[0]!
    await fill(user, q(), '第一版')
    await user.click(save(form))
    await waitFor(() => expect(puts).toHaveLength(1))
    await fill(user, q(), '第二版')
    finish(true)
    await waitFor(() => expect(stored.landing_content['zh-CN']?.faq?.[0]?.q).toBe('第一版'))
    await waitFor(() => expect(save(form)).toBeEnabled())
    expect(q()).toHaveValue('第二版')
    answer = () => true
    await user.click(save(form))
    await waitFor(() => expect(stored.landing_content['zh-CN']?.faq?.[0]?.q).toBe('第二版'))
  })

  it('links to the section only while the home page has it', async () => {
    answer = () =>
      reply(400, { code: 'validation_failed', message: 'invalid', errors: { landing_sections: ['no'] } })
    const { form, user } = await openPage()
    expect(screen.getByRole('link', { name: '在首页查看' })).toHaveAttribute('href', '/#faq')
    await user.click(form.getByRole('switch', { name: '在首页显示' }))
    await user.click(save(form))
    expect(await form.findByText('no')).toBeInTheDocument()
    expect(form.getByRole('switch', { name: '在首页显示' })).not.toBeChecked()
    expect(screen.getByRole('link', { name: '在首页查看' })).toBeInTheDocument()

    answer = () => true
    await user.click(save(form))
    await waitFor(() => expect(screen.queryByRole('link', { name: '在首页查看' })).toBeNull())
    await user.click(form.getByRole('switch', { name: '在首页显示' }))
    await user.click(save(form))
    await waitFor(() => expect(stored.landing_sections).toEqual(LANDING_SECTIONS))
  })

  it('asks before leaving with unsaved questions', async () => {
    const { form, router, user } = await openPage()
    await fill(user, form.getAllByRole('textbox', { name: '问题' })[0]!, '改过')
    void router.navigate({ to: '/admin/settings' })
    const dialog = within(await screen.findByRole('alertdialog'))
    expect(dialog.getByText('常见问题有未保存的更改，离开后将丢失。')).toBeInTheDocument()
    await user.click(dialog.getByRole('button', { name: '取消' }))
    expect(router.state.location.pathname).toBe('/admin/faq')
    expect(form.getAllByRole('textbox', { name: '问题' })[0]).toHaveValue('改过')
  })

  it('is for administrators only: staff do not see it and are sent to the tickets', async () => {
    const { router } = openApp(staff)
    await waitFor(() => expect(router.state.location.pathname).toBe('/admin/tickets'), { timeout: 15_000 })
    const nav = await screen.findAllByRole('link', { name: '知识库' }, { timeout: 15_000 })
    expect(nav[0]).toHaveAttribute('href', '/admin/knowledge')
    expect(screen.queryByRole('link', { name: '常见问题' })).toBeNull()
  })
})

describe('questions model', () => {
  it('puts the section where it was, or behind everything it follows by default', () => {
    expect(withFaqShown(['faq', 'plans'], true)).toEqual(['faq', 'plans'])
    expect(withFaqShown(['faq', 'plans'], false)).toEqual(['plans'])
    expect(
      withFaqShown(
        LANDING_SECTIONS.filter((s) => s !== 'faq'),
        true,
      ),
    ).toEqual(LANDING_SECTIONS)
    expect(withFaqShown(['clients', 'plans', 'cta'], true)).toEqual(['clients', 'plans', 'faq', 'cta'])
    expect(withFaqShown(['cta'], true)).toEqual(['faq', 'cta'])
    expect(withFaqShown([], true)).toEqual(['faq'])
  })

  it('stores a list only while it differs from the built-in one', () => {
    const usual = [{ q: '1', a: '2' }]
    expect(
      toStored(
        [
          { q: '1 ', a: ' 2' },
          { q: ' ', a: '' },
        ],
        usual,
      ),
    ).toEqual([])
    expect(toStored([{ q: '1', a: '3' }], usual)).toEqual([{ q: '1', a: '3' }])
    expect(toStored([], usual)).toEqual([])
  })

  it('saves nothing that is on the server already', () => {
    const now = { content: { en: { faq: [{ a: '2', q: '1' }] } }, sections: LANDING_SECTIONS }
    expect(faqPatch(now, { en: [{ q: '1', a: '2' }], 'zh-CN': [] }, true)).toEqual({})
    expect(faqPatch(now, { en: [] }, undefined)).toEqual({ landing_content: {} })
  })
})
