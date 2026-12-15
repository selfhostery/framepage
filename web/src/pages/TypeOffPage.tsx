import { useTranslation } from 'react-i18next'
import { Plus } from 'lucide-react'
import { useUpdateMe, useAccount, withLibraryType, type LibraryType } from '../api/auth'
import { Button } from '../components/ui/Button'
import { FormError } from '../components/ui/FormError'
import { errorMessage } from '../lib/errors'

/**
 * /movies, /series, /books or /manga while the user's library doesn't hold that type (an old
 * link, a bookmark): says so, with a button that turns the type on, as
 * Settings → Library does; the page then becomes My movies or My series.
 * What the library had of the type is kept on the server and comes back.
 */
export function TypeOffPage({ type }: { type: LibraryType }) {
  const { t } = useTranslation()
  const account = useAccount()
  const turnOn = useUpdateMe(account)
  const s = ({ movie: 'Movies', series: 'Series', book: 'Books', manga: 'Manga' } as const)[type]
  return (
    <section aria-labelledby="type-off" className="flex max-w-2xl flex-col gap-4">
      <h1 id="type-off" className="text-fluid-xl font-extrabold tracking-tight text-balance">
        {t(`libraryTypes.off${s}`)}
      </h1>
      <div className="flex flex-col items-start gap-4 rounded-2xl border border-line bg-surface p-5">
        <p className="max-w-prose text-muted">{t(`libraryTypes.offText${s}`)}</p>
        <FormError>{turnOn.error ? errorMessage(t, turnOn.error) : null}</FormError>
        <Button type="button" disabled={turnOn.isPending} onClick={() => turnOn.save({ libraryTypes: withLibraryType(account, type) })} className="gap-2">
          <Plus aria-hidden="true" strokeWidth={2} className="size-4.5" />
          {t(`libraryTypes.offAction${s}`)}
        </Button>
      </div>
    </section>
  )
}
