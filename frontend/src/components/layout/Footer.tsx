import { APP_NAME } from '../../config'
import { Logo } from '../Logo'

export function Footer() {
  return (
    <footer className="mt-16 bg-brand-900">
      <div className="container-page flex flex-col gap-6 py-10 md:flex-row md:items-start md:justify-between">
        <Logo />
        <div className="max-w-xl space-y-2 text-sm text-muted">
          <p>
            {APP_NAME} is a demo project built for an internship assignment. It is not affiliated with, endorsed by or
            connected to Eneba. No real payments are taken and no real game keys are sold.
          </p>
          <p>Game data and cover art provided by IGDB.com.</p>
        </div>
      </div>
    </footer>
  )
}
