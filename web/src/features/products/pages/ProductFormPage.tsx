import { useState, type ChangeEvent, type FormEvent } from 'react'
import { Select } from '@/components/ui/Select'
import { useTranslation } from 'react-i18next'
import { Link, useNavigate, useParams } from 'react-router'
import { useCreateProduct, useProduct, useUpdateProduct, type Product, type ProductInput } from '@/features/products/api'
import { attributesFromValues, valuesFromAttributes, type AttributeValues } from '@/features/products/attributes'
import { AttributeFields } from '@/features/products/components/AttributeFields'
import { useCategories, type TemplateField } from '@/features/categories/api'
import { Field } from '@/components/ui/Field'
import { ErrorWithRetry, Loading } from '@/components/ui/Status'
import { ApiError, isApiError } from '@/lib/api'
import { errorMessage, fieldErrorMessage } from '@/lib/errors'
import i18n from '@/i18n'
import { cx, ui } from '@/lib/ui'

// The same screen creates (/products/new) and edits (/products/:id/edit).
// If the route carries :id, it is an edit.
export function ProductFormPage() {
  const { id } = useParams()
  return id ? <EditProduct id={id} /> : <ProductForm />
}

// EditProduct loads the product first and then renders the filled-in form.
function EditProduct({ id }: { id: string }) {
  const { t } = useTranslation()
  const query = useProduct(id)

  if (query.isPending) return <Loading text={t('products.loadingOne')} />
  if (query.isError) {
    if (isApiError(query.error, 404)) {
      return <p className={ui.state}>{t('products.notFound')}</p>
    }
    return <ErrorWithRetry error={query.error} onRetry={() => query.refetch()} />
  }
  return <ProductForm product={query.data} />
}

// Inputs always handle text, even when the field is a number. That is why the
// form has its own type and is converted to ProductInput on submit.
type Values = {
  sku: string
  name: string
  unit: string
  min_stock: string
  target_stock: string
  supplier: string
  barcode: string
}

type FieldErrors = Partial<Record<keyof Values | 'category_id', string>>

function ProductForm({ product }: { product?: Product }) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const create = useCreateProduct()
  const update = useUpdateProduct(product?.id ?? '')
  const mutation = product ? update : create

  const [values, setValues] = useState<Values>({
    sku: product?.sku ?? '',
    name: product?.name ?? '',
    unit: product?.unit ?? t('products.form.units').split(',')[0],
    min_stock: String(product?.min_stock ?? 0),
    target_stock: product?.target_stock != null ? String(product.target_stock) : '',
    supplier: product?.supplier ?? '',
    barcode: product?.barcode ?? '',
  })
  const [errors, setErrors] = useState<FieldErrors>({})
  const [generalError, setGeneralError] = useState('')

  // Category and its template. The attribute inputs follow the template of
  // the chosen category.
  const categories = useCategories()
  const [categoryId, setCategoryId] = useState(product?.category_id ?? '')
  const schema: TemplateField[] = categories.data?.find((c) => c.id === categoryId)?.attribute_schema ?? []
  const [attributeValues, setAttributeValues] = useState<AttributeValues>(() =>
    stringValues(product?.attributes ?? {}),
  )
  const [attributeErrors, setAttributeErrors] = useState<Record<string, string>>({})

  // Changing the category keeps the values whose key the new template also has.
  function changeCategory(id: string) {
    setCategoryId(id)
    setAttributeErrors({})
  }

  function change(field: keyof Values) {
    return (e: ChangeEvent<HTMLInputElement>) => setValues({ ...values, [field]: e.target.value })
  }

  function submit(e: FormEvent) {
    e.preventDefault()
    setGeneralError('')

    const found = validate(values)
    const { attributes, errors: attrErrors } = attributesFromValues(schema, valuesFromAttributes(schema, attributeValues))
    setErrors(found)
    setAttributeErrors(attrErrors)
    if (Object.keys(found).length > 0 || Object.keys(attrErrors).length > 0) return

    const input: ProductInput = {
      // Only the attributes of the current template are sent: the ones of a
      // category the person switched away from are dropped.
      category_id: categoryId || null,
      attributes,
      sku: values.sku.trim(),
      name: values.name.trim(),
      unit: values.unit.trim(),
      min_stock: Number(values.min_stock),
      // Empty = no target of its own (the purchase list uses twice the minimum).
      target_stock: values.target_stock.trim() === '' ? null : Number(values.target_stock),
      // An empty text is sent as null ("has no supplier").
      supplier: values.supplier.trim() || null,
      barcode: values.barcode.trim() || null,
    }

    mutation.mutate(input, {
      onSuccess: (saved) => navigate(`/products/${saved.id}`),
      onError: (error) => {
        const { byField, byAttribute, general } = apiErrors(error)
        setErrors(byField)
        setAttributeErrors(byAttribute)
        setGeneralError(general)
      },
    })
  }

  const title = product ? t('products.form.editTitle', { name: product.name }) : t('products.form.newTitle')
  const backTo = product ? `/products/${product.id}` : '/products'
  // Suggestions for the unit in the current language; anyone can type another one.
  const units = t('products.form.units').split(',')

  return (
    <>
      <Link to={backTo} className={ui.backLink}>
        {t('common.back')}
      </Link>
      <header className={ui.pageHeader}>
        <h1>{title}</h1>
      </header>

      <form onSubmit={submit} noValidate className={cx(ui.card, ui.form)}>
        <div className={ui.formRow}>
          <Field
            label={t('products.fields.sku')}
            autoFocus
            hint={t('products.form.skuHint')}
            value={values.sku}
            onChange={change('sku')}
            error={errors.sku}
          />
          <Field
            label={t('products.fields.barcode')}
            hint={t('products.form.barcodeHint')}
            value={values.barcode}
            onChange={change('barcode')}
            error={errors.barcode}
            // A scanner presses Enter at the end; here we do not want that to
            // submit a half-filled form.
            onKeyDown={(e) => e.key === 'Enter' && e.preventDefault()}
          />
        </div>

        <Field label={t('products.fields.name')} value={values.name} onChange={change('name')} error={errors.name} />

        <div className={ui.formRow}>
          <Field
            label={t('products.fields.unit')}
            list="units"
            value={values.unit}
            onChange={change('unit')}
            error={errors.unit}
          />
          {/* datalist gives suggestions but lets anyone type any unit. */}
          <datalist id="units">
            {units.map((u) => (
              <option key={u} value={u} />
            ))}
          </datalist>
          <Field
            label={t('products.fields.minStock')}
            type="number"
            min={0}
            step="any"
            inputMode="decimal"
            hint={t('products.form.minStockHint')}
            value={values.min_stock}
            onChange={change('min_stock')}
            error={errors.min_stock}
          />
          <Field
            label={t('products.fields.targetStock')}
            type="number"
            min={0}
            step="any"
            inputMode="decimal"
            hint={t('products.form.targetStockHint')}
            value={values.target_stock}
            onChange={change('target_stock')}
            error={errors.target_stock}
          />
        </div>

        <div className={ui.field}>
          <label htmlFor="product-category">{t('products.fields.category')}</label>
          <Select
            id="product-category"
            value={categoryId}
            onChange={changeCategory}
            aria-invalid={errors.category_id ? true : undefined}
            disabled={categories.isPending}
            options={[
              { value: '', label: t('products.form.noCategory') },
              ...(categories.data ?? []).map((c) => ({ value: c.id, label: c.name })),
            ]}
          />
          {errors.category_id ? (
            <p className={ui.fieldError}>{errors.category_id}</p>
          ) : (
            <p className={ui.fieldHint}>{t('products.form.categoryHint')}</p>
          )}
        </div>

        {categoryId && (
          <fieldset>
            <legend>{t('products.form.attributes')}</legend>
            <AttributeFields
              schema={schema}
              values={attributeValues}
              errors={attributeErrors}
              onChange={(key, value) => setAttributeValues({ ...attributeValues, [key]: value })}
            />
          </fieldset>
        )}

        <Field
          label={t('products.fields.supplier')}
          hint={t('products.form.optional')}
          value={values.supplier}
          onChange={change('supplier')}
          error={errors.supplier}
        />

        {generalError && (
          <p className={ui.notice('error')} role="alert">
            {generalError}
          </p>
        )}

        <div className={ui.formActions}>
          <Link to={backTo} className={ui.button()}>
            {t('common.cancel')}
          </Link>
          <button type="submit" className={ui.button('primary')} disabled={mutation.isPending}>
            {mutation.isPending ? t('products.form.saving') : product ? t('products.form.save') : t('products.form.create')}
          </button>
        </div>
      </form>
    </>
  )
}

// validate runs on submit, so it reads the texts with i18n.t (outside a
// component there is no useTranslation).
function validate(v: Values): FieldErrors {
  const errors: FieldErrors = {}
  if (!v.sku.trim()) errors.sku = i18n.t('products.form.missingSku')
  if (!v.name.trim()) errors.name = i18n.t('products.form.missingName')
  if (!v.unit.trim()) errors.unit = i18n.t('products.form.missingUnit')
  const min = Number(v.min_stock)
  if (v.min_stock.trim() === '' || Number.isNaN(min)) errors.min_stock = i18n.t('products.form.notANumber')
  else if (min < 0) errors.min_stock = i18n.t('fieldErrors.negative')
  if (v.target_stock.trim() !== '') {
    const target = Number(v.target_stock)
    if (Number.isNaN(target)) errors.target_stock = i18n.t('products.form.notANumber')
    else if (target < 0) errors.target_stock = i18n.t('fieldErrors.negative')
    else if (!errors.min_stock && target < min) errors.target_stock = i18n.t('fieldErrors.below_min')
  }
  return errors
}

// apiErrors splits an API error between the form's fields and a general
// message for whatever does not fit any field.
function apiErrors(error: Error): { byField: FieldErrors; byAttribute: Record<string, string>; general: string } {
  const none = { byField: {}, byAttribute: {} }
  if (!(error instanceof ApiError)) return { ...none, general: errorMessage(error) }

  switch (error.code) {
    case 'duplicate_sku': // 409
      return { ...none, byField: { sku: errorMessage(error) }, general: '' }
    case 'duplicate_barcode': // 409
      return { ...none, byField: { barcode: errorMessage(error) }, general: '' }
    case 'category_not_found':
      return { ...none, byField: { category_id: errorMessage(error) }, general: '' }
    case 'invalid_input': {
      // details = { "sku": "required", "attributes.diameter_mm": "must_be_number" }
      const byField: FieldErrors = {}
      const byAttribute: Record<string, string> = {}
      const others: string[] = []
      for (const [field, code] of Object.entries(error.details)) {
        if (field in formFields) byField[field as keyof Values | 'category_id'] = fieldErrorMessage(code)
        else if (field.startsWith('attributes.')) byAttribute[field.slice('attributes.'.length)] = fieldErrorMessage(code)
        else others.push(fieldErrorMessage(code))
      }
      return { byField, byAttribute, general: others.join('. ') }
    }
    default:
      return { ...none, general: errorMessage(error) }
  }
}

const formFields: Record<keyof Values | 'category_id', true> = {
  category_id: true,
  sku: true,
  name: true,
  unit: true,
  min_stock: true,
  target_stock: true,
  supplier: true,
  barcode: true,
}

// stringValues turns a saved product's attributes into input texts.
function stringValues(attributes: Record<string, unknown>): AttributeValues {
  const values: AttributeValues = {}
  for (const [key, value] of Object.entries(attributes)) {
    values[key] = value === null || value === undefined ? '' : String(value)
  }
  return values
}
