import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useCallback, useState } from 'react'

import { GetMikanAccount } from '../../api/mikan'
import type { main } from '../../api/models'
import { accountRetryMs } from '../../utils/mikanAccount'

/** Query key of the active subscription's account on its mikan panel. */
export function mikanAccountKey(profileId: string, revision: string) {
  return ['mikan-account', profileId, revision] as const
}

/**
 * The active subscription's account on its mikan panel (GetMikanAccount).
 * Keyed by the profile and a revision that moves when its subscription was
 * fetched again, so the navigation and the Account screen follow a profile that
 * became, or stopped being, a mikan panel's. Every caller with the same key
 * shares one query: App.tsx (the navigation item), the Account screen and the
 * report button.
 */
export function useMikanAccount(
  profileId: string | undefined,
  revision: string,
) {
  const qc = useQueryClient()
  const id = profileId ?? ''
  const q = useQuery({
    queryKey: mikanAccountKey(id, revision),
    queryFn: () => GetMikanAccount(false) as Promise<main.MikanAccount>,
    enabled: id !== '',
    staleTime: 60_000,
    // A new revision of the same profile keeps showing the last account while
    // it is asked again, so the screen does not blink; another profile does not.
    placeholderData: (prev, prevQuery) =>
      prevQuery?.queryKey[1] === id ? prev : undefined,
    // A first read the panel did not answer (offline at start, a 429) is asked
    // again: until it answers, the Account item stays hidden.
    refetchInterval: (query) => accountRetryMs(query.state.data),
  })
  // refresh asks the panel past the query (GetMikanAccount(true)), so its wait
  // is kept here for busy.
  const [refreshing, setRefreshing] = useState(false)
  const setAccount = useCallback(
    (next: main.MikanAccount) =>
      qc.setQueryData(mikanAccountKey(id, revision), next),
    [qc, id, revision],
  )
  const refresh = useCallback(async () => {
    setRefreshing(true)
    try {
      const next = (await GetMikanAccount(true)) as main.MikanAccount
      setAccount(next)
      return next
    } finally {
      setRefreshing(false)
    }
  }, [setAccount])
  return {
    account: q.data ?? null,
    busy: q.isFetching || refreshing,
    refresh,
    setAccount,
  }
}
