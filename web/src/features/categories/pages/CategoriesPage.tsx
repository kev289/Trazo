import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { useCategories } from '@/features/categories/api'
import { ErrorWithRetry, Loading } from '@/components/ui/Status'
import { ui } from '@/lib/ui'

// List of categories, with how many fields and products each one has.
export function CategoriesPage() {
  const { t } = useTranslation()
  const query = useCategories()

  return (
    <>
      <Link to="/settings" className={ui.backLink}>
        {t('settings.backToSettings')}
      </Link>
      <header className={ui.pageHeader}>
        <h1>{t('categories.title')}</h1>
        <div className={ui.pageHeaderActions}>
          <Link to="/settings/categories/new" className={ui.button('primary')}>
            {t('categories.new')}
          </Link>
        </div>
      </header>
      <p className="text-muted">{t('categories.intro')}</p>

      {query.isPending ? (
        <Loading text={t('categories.loading')} />
      ) : query.isError ? (
        <ErrorWithRetry error={query.error} onRetry={() => query.refetch()} />
      ) : query.data.length === 0 ? (
        <p className={ui.state}>{t('categories.empty')}</p>
      ) : (
        <section className={ui.cardTable}>
          <table className={ui.table}>
            <thead>
              <tr>
                <th>{t('categories.name')}</th>
                <th className={ui.numHead}>{t('categories.fields')}</th>
                <th className={ui.numHead}>{t('categories.products')}</th>
              </tr>
            </thead>
            <tbody>
              {query.data.map((c) => (
                <tr key={c.id} className={ui.rowLink}>
                  <td>
                    <Link to={`/settings/categories/${c.id}`}>{c.name}</Link>
                  </td>
                  <td className={ui.numCell}>{c.attribute_schema.length}</td>
                  <td className={ui.numCell}>{c.product_count}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </section>
      )}
    </>
  )
}
