import { Outlet } from 'react-router-dom'
import { NavBar } from './NavBar'
import { ToastProvider } from '../context/ToastContext'

export function Layout(): JSX.Element {
  return (
    <ToastProvider>
      <div className="min-h-screen bg-gray-50">
        <NavBar />
        <main className="mx-auto max-w-7xl px-4 py-8 sm:px-6 lg:px-8">
          <Outlet />
        </main>
      </div>
    </ToastProvider>
  )
}
