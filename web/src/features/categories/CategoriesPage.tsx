import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { useCategories } from './api'
import { ErrorWithRetry, Loading } from '../../components/Status'

// List of categories, with how many fields and products each one has.
export function CategoriesPage() {
  const { t } = useTranslation()
  const query = useCategories()

  return (
    <>
      <Link to="/settings" className="back-link">
        {t('settings.backToSettings')}
      </Link>
      <header className="page-header">
        <h1>{t('categories.title')}</h1>
        <div className="page-header__actions">
          <Link to="/settings/categories/new" className="btn btn--primary">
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
        <p className="state">{t('categories.empty')}</p>
      ) : (
        <section className="card card--table">
          <table className="table">
            <thead>
              <tr>
                <th>{t('categories.name')}</th>
                <th className="num">{t('categories.fields')}</th>
                <th className="num">{t('categories.products')}</th>
              </tr>
            </thead>
            <tbody>
              {query.data.map((c) => (
                <tr key={c.id} className="row-link">
                  <td>
                    <Link to={`/settings/categories/${c.id}`}>{c.name}</Link>
                  </td>
                  <td className="num">{c.attribute_schema.length}</td>
                  <td className="num">{c.product_count}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </section>
      )}
    </>
  )
}
