import { useMemo, useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import clsx from 'clsx'

import { ApiError, request } from '@/api/client'
import { useGitHub, useGitHubAvailableRepos } from '@/api/queries'
import type { GitHubRemoteRepo, GitHubState } from '@/api/types'
import { useLanguage, useT, type MessageKey, type Translate } from '@/i18n'
import { Card } from '@/components/ui/Card'
import { ActionStatus, Button, Field, FormActions, TextInput } from '@/components/ui/Form'
import { ErrorState, LoadingRows } from '@/components/ui/State'

const NEW_TOKEN_URL = 'https://github.com/settings/personal-access-tokens/new'

/** Turns an api error into a sentence; the server's statuses say what went wrong. */
function errorText(error: unknown, t: Translate, badRequest: MessageKey = 'github.settings.error.rejected'): string {
  const status = error instanceof ApiError ? error.status : 0
  const key: MessageKey | null =
    status === 400
      ? badRequest
      : status === 409
        ? 'github.settings.error.disabled'
        : status === 429
          ? 'github.settings.error.rateLimited'
          : status === 502
            ? 'github.settings.error.unreachable'
            : null
  return key ? t(key) : (error as Error).message
}

function useGitHubMutation<TInput>(send: (input: TInput) => Promise<GitHubState>, onDone?: () => void) {
  const client = useQueryClient()
  return useMutation({
    mutationFn: send,
    onSuccess: async (state) => {
      client.setQueryData(['github'], { ...state, repos: state.repos ?? [] })
      await Promise.all([
        client.invalidateQueries({ queryKey: ['github-available'] }),
        client.invalidateQueries({ queryKey: ['github-stats'] }),
      ])
      onDone?.()
    },
  })
}

export function GitHubTab() {
  const t = useT()
  const stateQuery = useGitHub()
  const state = stateQuery.data

  if (stateQuery.isPending) {
    return (
      <Card>
        <LoadingRows rows={4} />
      </Card>
    )
  }
  if (stateQuery.isError || !state) {
    return <ErrorState message={t('github.loadError')} onRetry={() => stateQuery.refetch()} />
  }
  if (!state.enabled) {
    return (
      <Card title={t('github.title')}>
        <p className="text-sm text-fg-muted">{t('github.settings.intro')}</p>
        <p className="mt-3 rounded-control border border-warn/40 px-3 py-2 text-sm text-fg">
          {t(state.disabled_reason === 'invalid' ? 'github.settings.disabledInvalid' : 'github.settings.disabledMissing')}
        </p>
      </Card>
    )
  }

  const healthy = state.connected && state.status === 'ok'
  return (
    <>
      <ConnectionCard state={state} />
      {healthy && <ReposCard state={state} />}
    </>
  )
}

function ConnectionCard({ state }: { state: GitHubState }) {
  const t = useT()
  const language = useLanguage()
  const [token, setToken] = useState('')
  const [replacing, setReplacing] = useState(false)
  const [confirming, setConfirming] = useState(false)

  const connect = useGitHubMutation(
    (value: string) => request<GitHubState>('/github/token', { method: 'PUT', body: { token: value } }),
    () => {
      setToken('')
      setReplacing(false)
    },
  )
  const disconnect = useGitHubMutation(() => request<GitHubState>('/github', { method: 'DELETE' }), () => setConfirming(false))
  const sync = useMutation({ mutationFn: () => request<{ message: string }>('/github/sync', { method: 'POST' }) })

  const broken = state.status === 'token_invalid' || state.status === 'token_unreadable'
  const askToken = !state.connected || broken || replacing
  const time = (value: string) =>
    new Date(value).toLocaleString(language, { day: 'numeric', month: 'short', hour: '2-digit', minute: '2-digit' })

  return (
    <Card
      title={t('github.title')}
      meta={state.connected ? t('github.connectedAs', { login: state.login }) : undefined}
    >
      <p className="text-sm text-fg-muted">{t('github.settings.intro')}</p>

      {state.connected && (
        <p className="mt-3 text-sm text-fg-muted">
          {t('github.connectedAs', { login: state.login })} ·{' '}
          {state.last_sync_at ? t('github.lastSync', { time: time(state.last_sync_at) }) : t('github.neverSynced')}
        </p>
      )}
      {state.status === 'token_unreadable' && (
        <p className="mt-3 rounded-control border border-danger/50 px-3 py-2 text-sm text-fg">{t('github.settings.unreadable')}</p>
      )}
      {state.status === 'token_invalid' && (
        <p className="mt-3 rounded-control border border-danger/50 px-3 py-2 text-sm text-fg">{t('github.settings.invalid')}</p>
      )}
      {state.paused_until && (
        <p className="mt-3 text-sm text-fg-muted">{t('github.settings.paused', { time: time(state.paused_until) })}</p>
      )}
      {state.last_error && !broken && (
        <p className="mt-3 text-xs break-words text-fg-subtle">{t('github.settings.syncError', { error: state.last_error })}</p>
      )}

      {askToken && (
        <form
          className="mt-4"
          onSubmit={(event) => {
            event.preventDefault()
            if (token.trim()) connect.mutate(token.trim())
          }}
        >
          <Field
            label={t('github.settings.tokenLabel')}
            hint={
              <>
                {t('github.settings.tokenHint')}{' '}
                <a href={NEW_TOKEN_URL} target="_blank" rel="noreferrer noopener" className="text-accent hover:text-fg">
                  {t('github.settings.createToken')}
                </a>
              </>
            }
          >
            {(id) => (
              <TextInput
                id={id}
                type="password"
                autoComplete="off"
                spellCheck={false}
                value={token}
                placeholder="github_pat_…"
                onChange={(event) => setToken(event.target.value)}
              />
            )}
          </Field>
          <FormActions
            status={
              connect.isPending ? (
                <span className="text-xs text-fg-subtle">{t('github.settings.checking')}</span>
              ) : connect.isError ? (
                <ActionStatus state="error" message={errorText(connect.error, t)} />
              ) : undefined
            }
          >
            {replacing && (
              <Button type="button" onClick={() => setReplacing(false)}>
                {t('github.settings.cancel')}
              </Button>
            )}
            <Button type="submit" variant="primary" disabled={!token.trim() || connect.isPending}>
              {t('github.settings.connect')}
            </Button>
          </FormActions>
        </form>
      )}

      {state.connected && (
        <FormActions
          status={
            sync.isSuccess ? (
              <ActionStatus state="success" message={t('github.settings.syncStarted')} />
            ) : sync.isError ? (
              <ActionStatus state="error" message={errorText(sync.error, t)} />
            ) : disconnect.isError ? (
              <ActionStatus state="error" message={errorText(disconnect.error, t)} />
            ) : undefined
          }
        >
          {state.status === 'ok' && (
            <Button disabled={sync.isPending} onClick={() => sync.mutate()}>
              {t('github.settings.syncNow')}
            </Button>
          )}
          {!askToken && <Button onClick={() => setReplacing(true)}>{t('github.settings.replaceToken')}</Button>}
          <Button
            variant="danger"
            disabled={disconnect.isPending}
            onClick={() => (confirming ? disconnect.mutate(undefined) : setConfirming(true))}
            onBlur={() => setConfirming(false)}
          >
            {confirming ? t('github.settings.confirmDisconnect') : t('github.settings.disconnect')}
          </Button>
        </FormActions>
      )}
    </Card>
  )
}

type Row = GitHubRemoteRepo & { stored: boolean; missing: boolean }

function ReposCard({ state }: { state: GitHubState }) {
  const t = useT()
  const available = useGitHubAvailableRepos(true)
  const [filter, setFilter] = useState('')
  // github_id -> project override ('' = by name)
  const [picked, setPicked] = useState<Map<number, string>>(
    () => new Map(state.repos.map((repo) => [repo.github_id, repo.project])),
  )
  const save = useGitHubMutation((body: { repos: { github_id: number; project: string }[] }) =>
    request<GitHubState>('/github/repos', { method: 'PUT', body }),
  )

  const rows: Row[] = useMemo(() => {
    const list = available.data ?? []
    const seen = new Set(list.map((repo) => repo.github_id))
    const stored = new Set(state.repos.map((repo) => repo.github_id))
    const missing = state.repos
      .filter((repo) => !seen.has(repo.github_id))
      .map((repo) => ({
        github_id: repo.github_id,
        full_name: repo.full_name,
        default_branch: repo.default_branch,
        private: repo.private,
        archived: false,
        pushed_at: '',
        stored: true,
        missing: true,
      }))
    return [...missing, ...list.map((repo) => ({ ...repo, stored: stored.has(repo.github_id), missing: false }))]
  }, [available.data, state.repos])

  const needle = filter.trim().toLowerCase()
  const shown = needle ? rows.filter((row) => row.full_name.toLowerCase().includes(needle)) : rows
  const errors = new Map(state.repos.filter((repo) => repo.last_error).map((repo) => [repo.github_id, repo.last_error]))

  function toggle(id: number) {
    const next = new Map(picked)
    if (next.has(id)) next.delete(id)
    else next.set(id, '')
    setPicked(next)
  }

  function setProject(id: number, project: string) {
    setPicked(new Map(picked).set(id, project))
  }

  return (
    <Card title={t('github.settings.reposTitle')} meta={t('github.settings.selected', { n: picked.size })}>
      <p className="text-sm text-fg-muted">{t('github.settings.reposIntro')}</p>

      {available.isPending ? (
        <p className="mt-4 text-sm text-fg-subtle">{t('github.settings.reposLoading')}</p>
      ) : available.isError ? (
        <div className="mt-4 flex flex-wrap items-center gap-3">
          <p className="text-sm text-danger">
            {t('github.settings.reposError')} {errorText(available.error, t)}
          </p>
          <Button onClick={() => available.refetch()}>{t('github.retry')}</Button>
        </div>
      ) : rows.length === 0 ? (
        <p className="mt-4 text-sm text-fg-muted">{t('github.settings.reposEmpty')}</p>
      ) : (
        <>
          <div className="mt-4">
            <TextInput
              type="search"
              value={filter}
              placeholder={t('github.settings.reposFilter')}
              aria-label={t('github.settings.reposFilter')}
              onChange={(event) => setFilter(event.target.value)}
            />
          </div>
          <ul className="mt-3 max-h-[28rem] divide-y divide-ink-700 overflow-y-auto rounded-control border border-ink-700">
            {shown.length === 0 && <li className="px-3 py-3 text-sm text-fg-subtle">{t('github.settings.reposNoMatch')}</li>}
            {shown.map((row) => {
              const on = picked.has(row.github_id)
              const name = row.full_name.slice(row.full_name.indexOf('/') + 1)
              const error = errors.get(row.github_id)
              return (
                <li key={row.github_id} className={clsx('px-3 py-2', on && 'bg-ink-800/60')}>
                  <div className="flex flex-wrap items-center gap-x-3 gap-y-2">
                    <label className="flex min-w-0 flex-1 cursor-pointer items-center gap-2.5">
                      <input
                        type="checkbox"
                        checked={on}
                        onChange={() => toggle(row.github_id)}
                        className="h-4 w-4 shrink-0 accent-[var(--color-accent-strong)]"
                      />
                      <span className="min-w-0 truncate text-sm text-fg" title={row.full_name}>
                        {row.full_name}
                      </span>
                      {row.private && (
                        <span className="shrink-0 rounded-full border border-ink-600 px-1.5 text-[11px] text-fg-muted">
                          {t('github.settings.private')}
                        </span>
                      )}
                      {row.archived && (
                        <span className="shrink-0 rounded-full border border-ink-600 px-1.5 text-[11px] text-fg-muted">
                          {t('github.settings.archived')}
                        </span>
                      )}
                    </label>
                    {on && (
                      <div className="w-full sm:w-56">
                        <TextInput
                          value={picked.get(row.github_id) ?? ''}
                          placeholder={name}
                          aria-label={t('github.settings.project', { repo: row.full_name })}
                          onChange={(event) => setProject(row.github_id, event.target.value)}
                          className="py-1"
                        />
                      </div>
                    )}
                  </div>
                  {row.missing && <p className="mt-1 text-xs text-danger">{t('github.settings.error.unknownRepo')}</p>}
                  {error && <p className="mt-1 text-xs break-words text-fg-subtle">{t('github.settings.repoError', { error })}</p>}
                </li>
              )
            })}
          </ul>
        </>
      )}

      <FormActions
        status={
          save.isError ? (
            <ActionStatus state="error" message={errorText(save.error, t, 'github.settings.error.unknownRepo')} />
          ) : save.isSuccess ? (
            <ActionStatus state="success" message={t('github.settings.saved')} />
          ) : undefined
        }
      >
        <Button
          variant="primary"
          disabled={save.isPending || available.isPending}
          onClick={() =>
            save.mutate({ repos: [...picked.entries()].map(([github_id, project]) => ({ github_id, project: project.trim() })) })
          }
        >
          {t('github.settings.save')}
        </Button>
      </FormActions>
    </Card>
  )
}
