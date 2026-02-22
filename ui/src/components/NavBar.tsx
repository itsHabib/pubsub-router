import { useLocation, Link } from 'react-router-dom'
import { GlobalHealthBadge } from './GlobalHealthBadge'

interface NavLinkProps {
  to: string
  label: string
  currentPathname: string
}

function NavLink({ to, label, currentPathname }: NavLinkProps): JSX.Element {
  const isActive = currentPathname === to || currentPathname.startsWith(to + '/')

  return (
    <Link
      to={to}
      className={[
        'border-b-2 pb-1 text-sm font-medium transition-colors',
        isActive
          ? 'border-blue-400 text-white'
          : 'border-transparent text-gray-300 hover:border-gray-400 hover:text-white',
      ].join(' ')}
      aria-current={isActive ? 'page' : undefined}
    >
      {label}
    </Link>
  )
}

export function NavBar(): JSX.Element {
  const location = useLocation()

  return (
    <nav className="bg-gray-900 shadow-md">
      <div className="mx-auto flex h-14 max-w-7xl items-center justify-between px-4 sm:px-6 lg:px-8">
        {/* Brand */}
        <div className="flex items-center gap-8">
          <span className="text-lg font-bold tracking-tight text-white">PubSub Router</span>

          {/* Nav links */}
          <div className="flex items-center gap-6">
            <NavLink to="/topics" label="Topics" currentPathname={location.pathname} />
            <NavLink
              to="/subscriptions"
              label="Subscriptions"
              currentPathname={location.pathname}
            />
            <NavLink to="/health" label="Health" currentPathname={location.pathname} />
          </div>
        </div>

        {/* Right side */}
        <GlobalHealthBadge />
      </div>
    </nav>
  )
}
