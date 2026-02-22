import { HashRouter, Routes, Route, Navigate } from 'react-router-dom'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { lazy, Suspense } from 'react'
import { Layout } from './components/Layout'
import { Spinner } from './components/ui/Spinner'

const TopicsListPage = lazy(() => import('./pages/TopicsListPage'))
const TopicDetailPage = lazy(() => import('./pages/TopicDetailPage'))
const TopicCreatePage = lazy(() => import('./pages/TopicCreatePage'))
const SubscriptionsListPage = lazy(() => import('./pages/SubscriptionsListPage'))
const SubscriptionDetailPage = lazy(() => import('./pages/SubscriptionDetailPage'))
const SubscriptionCreatePage = lazy(() => import('./pages/SubscriptionCreatePage'))
const HealthView = lazy(() => import('./pages/HealthView'))

const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      staleTime: 30_000,
      retry: 1,
    },
  },
})

function PageFallback(): JSX.Element {
  return (
    <div className="flex items-center justify-center py-20">
      <Spinner size="lg" />
    </div>
  )
}

export default function App() {
  return (
    <QueryClientProvider client={queryClient}>
      <HashRouter>
        <Routes>
          <Route path="/" element={<Navigate to="/topics" replace />} />
          <Route element={<Layout />}>
            <Route
              path="/topics"
              element={
                <Suspense fallback={<PageFallback />}>
                  <TopicsListPage />
                </Suspense>
              }
            />
            <Route
              path="/topics/new"
              element={
                <Suspense fallback={<PageFallback />}>
                  <TopicCreatePage />
                </Suspense>
              }
            />
            <Route
              path="/topics/:id"
              element={
                <Suspense fallback={<PageFallback />}>
                  <TopicDetailPage />
                </Suspense>
              }
            />
            <Route
              path="/subscriptions"
              element={
                <Suspense fallback={<PageFallback />}>
                  <SubscriptionsListPage />
                </Suspense>
              }
            />
            <Route
              path="/subscriptions/new"
              element={
                <Suspense fallback={<PageFallback />}>
                  <SubscriptionCreatePage />
                </Suspense>
              }
            />
            <Route
              path="/subscriptions/:id"
              element={
                <Suspense fallback={<PageFallback />}>
                  <SubscriptionDetailPage />
                </Suspense>
              }
            />
            <Route
              path="/health"
              element={
                <Suspense fallback={<PageFallback />}>
                  <HealthView />
                </Suspense>
              }
            />
          </Route>
        </Routes>
      </HashRouter>
    </QueryClientProvider>
  )
}
