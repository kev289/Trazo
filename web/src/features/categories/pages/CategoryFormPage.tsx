import { useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useNavigate, useParams } from 'react-router'
import {
  useCategory,
  useCreateCategory,
  useDeleteCategory,
  useUpdateCategory,
  type Category,
  type TemplateField,
} from '@/features/categories/api'
import { templateErrors, useTemplateEditor, type TemplateRow } from '@/features/categories/template'
import { TemplateEditor } from '@/features/categories/components/TemplateEditor'
import { Field } from '@/components/ui/Field'
import { ErrorWithRetry, Loading } from '@/components/ui/Status'
import { ApiError, isApiError } from '@/lib/api'
import { errorMessage, fieldErrorMessage } from '@/lib/errors'
import i18n from '@/i18n'
import { cx, ui } from '@/lib/ui'

// The same screen creates (/settings/categories/new) and edits
// (/settings/categories/:id) a category and its template.
export function CategoryFormPage() {
  const { id } = useParams()
  return id ? <EditCategory id={id} /> : <CategoryForm />
}

function EditCategory({ id }: { id: string }) {
  const { t } = useTranslation()
  const query = useCategory(id)
  if (query.isPending) return <Loading text={t('categories.loadingOne')} />
  if (query.isError) {
    if (isApiError(query.error, 404)) return <p className={ui.state}>{t('categories.notFound')}</p>
    return <ErrorWithRetry error={query.error} onRetry={() => query.refetch()} />
  }
  // key: if the category changes (another id), the form starts over.
  return <CategoryForm key={query.data.id} category={query.data} />
}

type Errors = {
  name?: string
  general?: string
  rows: ReturnType<typeof templateErrors>
}

function CategoryForm({ category }: { category?: Category }) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const create = useCreateCategory()
  const update = useUpdateCategory(category?.id ?? '')
  const mutation = category ? update : create
  const editor = useTemplateEditor(category?.attribute_schema ?? [])

  const [name, setName] = useState(category?.name ?? '')
  const [errors, setErrors] = useState<Errors>({ rows: {} })

  function submit(e: FormEvent) {
    e.preventDefault()
    if (!name.trim()) {
      setErrors({ name: t('categories.form.missingName'), rows: {} })
      return
    }
    setErrors({ rows: {} })
    mutation.mutate(
      { name: name.trim(), attribute_schema: editor.toSchema() },
      {
        onSuccess: () => navigate('/settings/categories'),
        onError: (error) => setErrors(apiErrors(error, editor.rows, category?.attribute_schema ?? [])),
      },
    )
  }

  return (
    <>
      <Link to="/settings/categories" className={ui.backLink}>
        {t('categories.backToList')}
      </Link>
      <header className={ui.pageHeader}>
        <h1>{category ? t('categories.form.editTitle', { name: category.name }) : t('categories.form.newTitle')}</h1>
      </header>

      <form onSubmit={submit} noValidate className={cx(ui.card, ui.form)}>
        <Field
          label={t('categories.name')}
          autoFocus={!category}
          value={name}
          onChange={(e) => setName(e.target.value)}
          error={errors.name}
          hint={t('categories.form.nameHint')}
        />

        {category && category.product_count > 0 && (
          <p className={ui.notice()} role="status">
            {t('categories.form.inUse', { count: category.product_count })}
          </p>
        )}

        <TemplateEditor
          rows={editor.rows}
          errors={errors.rows}
          onAdd={editor.add}
          onRemove={editor.remove}
          onMove={editor.move}
          onChange={editor.change}
        />

        {errors.general && (
          <p className={ui.notice('error')} role="alert">
            {errors.general}
          </p>
        )}

        <div className={ui.formActions}>
          <Link to="/settings/categories" className={ui.button()}>
            {t('common.cancel')}
          </Link>
          <button type="submit" className={ui.button('primary')} disabled={mutation.isPending}>
            {mutation.isPending
              ? t('categories.form.saving')
              : category
                ? t('categories.form.save')
                : t('categories.form.create')}
          </button>
        </div>
      </form>

      {category && category.product_count === 0 && <DeleteCategory id={category.id} />}
    </>
  )
}

// Deleting asks twice on the screen itself (no browser dialog): the first
// press shows the real button.
function DeleteCategory({ id }: { id: string }) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const remove = useDeleteCategory()
  const [confirming, setConfirming] = useState(false)

  return (
    <section className={cx(ui.card, ui.form, 'mt-4 border-danger')}>
      <h2>{t('categories.delete.title')}</h2>
      <p className="text-muted">{t('categories.delete.text')}</p>
      {remove.isError && (
        <p className={ui.notice('error')} role="alert">
          {errorMessage(remove.error)}
        </p>
      )}
      <div className={ui.formActions}>
        {confirming ? (
          <>
            <button type="button" className={ui.button()} onClick={() => setConfirming(false)}>
              {t('common.cancel')}
            </button>
            <button
              type="button"
              className={ui.button('danger')}
              disabled={remove.isPending}
              onClick={() => remove.mutate(id, { onSuccess: () => navigate('/settings/categories') })}
            >
              {t('categories.delete.confirm')}
            </button>
          </>
        ) : (
          <button type="button" className={ui.button()} onClick={() => setConfirming(true)}>
            {t('categories.delete.button')}
          </button>
        )}
      </div>
    </section>
  )
}

// apiErrors places each API error where the person will see it: the name, a
// row of the template, or a general message.
function apiErrors(error: Error, rows: TemplateRow[], saved: TemplateField[]): Errors {
  if (!(error instanceof ApiError)) return { general: errorMessage(error), rows: {} }

  switch (error.code) {
    case 'duplicate_category':
      return { name: errorMessage(error), rows: {} }
    case 'invalid_input': {
      const { name, attribute_schema: tooMany } = error.details
      return {
        name: name ? fieldErrorMessage(name) : undefined,
        general: tooMany ? fieldErrorMessage(tooMany) : undefined,
        rows: templateErrors(error.details, rows),
      }
    }
    case 'schema_breaks_products': {
      // details: { products: "2", "attributes.length_mm": "required" }
      const labels = new Map(saved.map((f) => [f.key, f.label]))
      rows.forEach((r) => labels.set(r.key, r.label))
      const problems = Object.entries(error.details)
        .filter(([key]) => key.startsWith('attributes.'))
        .map(([key, code]) => {
          const attribute = key.slice('attributes.'.length)
          return `${labels.get(attribute) || attribute}: ${fieldErrorMessage(code)}`
        })
      return {
        general: i18n.t('categories.form.breaksProducts', {
          count: Number(error.details.products ?? 0),
          problems: problems.join('; '),
        }),
        rows: {},
      }
    }
    default:
      return { general: errorMessage(error), rows: {} }
  }
}
