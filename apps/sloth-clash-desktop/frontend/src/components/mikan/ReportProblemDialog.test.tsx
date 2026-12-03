import { createInstance } from 'i18next'
import type { ComponentProps } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { I18nextProvider } from 'react-i18next'
import { beforeAll, describe, expect, it, vi } from 'vitest'

import type { main } from '../../api/models'
import ru from '../../locales/ru.json'

import { ReportProblemDialog, ReportProblemForm } from './ReportProblemDialog'

const i18n = createInstance()
beforeAll(async () => {
  await i18n.init({
    lng: 'ru',
    resources: { ru: { translation: ru } },
    interpolation: { escapeValue: false },
  })
})

type FormProps = ComponentProps<typeof ReportProblemForm>

const form = (over: Partial<FormProps>) =>
  renderToStaticMarkup(
    <I18nextProvider i18n={i18n}>
      <ReportProblemForm
        text=""
        onText={vi.fn()}
        withLogs
        onWithLogs={vi.fn()}
        previewOpen={false}
        onPreviewToggle={vi.fn()}
        preview={null}
        result={null}
        waitUntil={null}
        {...over}
      />
    </I18nextProvider>,
  )

const result = (over: Partial<main.MikanActionResult>) =>
  ({ ok: false, ...over }) as main.MikanActionResult

describe('ReportProblemForm', () => {
  it('says what is sent and to whom before anything is', () => {
    const html = form({ text: 'Не подключается 😀' })
    expect(html).toContain('Администратор провайдера получит ваш текст')
    expect(html).toContain('ссылки и токены подписки, UUID, пароли и ключи')
    // Letters as the panel counts them: the emoji is one.
    expect(html).toContain('17 из 4000')
    expect(html).toContain('Приложить логи')
    expect(html).toMatch(/<m3e-checkbox[^>]*checked=""/)
    expect(html).toContain('Что будет отправлено')
    expect(html).not.toContain('role="alert"')
  })

  it('drops the logs preview when the logs are not attached', () => {
    const html = form({ withLogs: false })
    expect(html).not.toMatch(/<m3e-checkbox[^>]*checked=""/)
    expect(html).not.toContain('Что будет отправлено')
  })

  it('shows the cleaned logs as they will leave, their size and the cut', () => {
    expect(form({ previewOpen: true, preview: 'loading' })).toContain(
      'Собираем логи…',
    )
    const html = form({
      previewOpen: true,
      preview: {
        logs: 'Kabosu 0.2.0 windows/amd64\n== app ==\n<b>x</b> token=•••\n',
        bytes: 2048,
        cut: true,
      } as main.MikanReportPreview,
    })
    expect(html).toContain('<pre class="acReportLogs mono">')
    expect(html).toContain('&lt;b&gt;x&lt;/b&gt; token=•••')
    expect(html).toContain('2.0 KB · старые строки не вошли')
  })

  it('says the wait the panel named while it lasts', () => {
    const html = form({
      waitUntil: Date.now() + 40_000,
      result: result({ code: 'failed' }),
    })
    expect(html).toContain(
      'Следующее сообщение можно отправить через 40 секунд.',
    )
    expect(html).not.toContain('Что-то пошло не так')
  })

  it('says the report was sent and its number', () => {
    const html = form({ result: result({ ok: true, reportId: 17 }) })
    expect(html).toContain('Отправлено. Сообщение №17')
    expect(html).toContain('role="status"')
  })

  it.each([
    [
      result({ code: 'report_later', retryAfter: 3600 }),
      'Следующее сообщение можно отправить через 60 минут.',
    ],
    [
      result({ code: 'reports_off' }),
      'Этот провайдер не принимает сообщения о проблемах.',
    ],
    [
      result({ code: 'too_large' }),
      'Сообщение слишком большое. Отправьте его без логов.',
    ],
    [result({ code: 'report_empty' }), 'Напишите, что случилось.'],
    [
      result({ code: 'offline' }),
      'Панель провайдера не ответила. Попробуйте позже.',
    ],
    [
      result({ code: 'too_many_requests', retryAfter: 30 }),
      'Слишком много запросов. Попробуйте через 30 секунд.',
    ],
    [result({ code: 'failed' }), 'Что-то пошло не так. Попробуйте позже.'],
  ])('says plainly why %o was not sent', (res, text) => {
    const html = form({ text: 'x', result: res })
    expect(html).toContain('role="alert"')
    expect(html).toContain(text)
  })
})

describe('ReportProblemDialog', () => {
  const dialog = (reportAfter: number | null) =>
    renderToStaticMarkup(
      <I18nextProvider i18n={i18n}>
        <ReportProblemDialog
          onClose={vi.fn()}
          onPreview={vi.fn()}
          onSend={vi.fn()}
          reportAfter={reportAfter}
        />
      </I18nextProvider>,
    )

  it('opens with Send off until there is a text', () => {
    const html = dialog(null)
    expect(html).toContain('Сообщить о проблеме')
    expect(html).toMatch(/<m3e-button[^>]*variant="filled"[^>]*disabled=""/)
    expect(html).toContain('0 из 4000')
    expect(html).not.toContain('role="alert"')
  })

  it('says at once how long the wait the panel named still lasts', () => {
    const html = dialog(Date.now() + 3600 * 1000)
    expect(html).toContain('role="alert"')
    expect(html).toContain(
      'Следующее сообщение можно отправить через 60 минут.',
    )
  })

  it('says nothing of a wait that is over', () => {
    expect(dialog(Date.now() - 1000)).not.toContain('role="alert"')
  })
})
