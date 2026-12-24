<template>
  <AppLayout>
    <div class="signal-admin-dashboard flex min-w-0 flex-col gap-4 sm:gap-6">
      <DashboardToolbar
        ref="toolbarRef"
        include-time
        v-model:startDate="startDate"
        v-model:endDate="endDate"
        :granularity="granularity"
        :granularity-items="granularityOptions"
        :granularity-label="t('admin.dashboard.granularity')"
        :refresh-label="t('common.refresh')"
        :refreshing="isDashboardRefreshing"
        @update:granularity="setGranularity"
        @dateRangeChange="onDateRangeChange"
        @granularityChange="onGranularityChange"
        @refresh="onRefresh"
      />

      <!-- Loading State -->
      <div
        v-if="showInitialSkeleton"
        class="flex flex-col gap-4 sm:gap-6"
        role="status"
        aria-busy="true"
        :aria-label="t('common.loading')"
        data-testid="admin-dashboard-skeleton"
      >
        <div class="grid grid-cols-2 gap-3 sm:gap-4 lg:grid-cols-4 lg:gap-px">
          <div
            v-for="i in 8"
            :key="i"
            class="h-32 animate-pulse motion-reduce:animate-none bg-default p-4 ring-1 ring-default sm:p-5"
            :class="corner(i - 1)"
          >
            <div class="mb-3 size-8 rounded-lg bg-elevated/80" />
            <div class="h-3 w-20 rounded bg-elevated/80" />
            <div class="mt-2.5 h-7 w-28 rounded bg-elevated/80" />
          </div>
        </div>
        <div class="grid grid-cols-2 gap-2.5 sm:gap-3 lg:grid-cols-4">
          <div v-for="i in 4" :key="i" class="h-16 animate-pulse motion-reduce:animate-none rounded-xl bg-default ring-1 ring-default" />
        </div>
      </div>

      <UAlert
        v-else-if="dashboardError && !loading && !stats"
        role="alert"
        color="error"
        variant="subtle"
        orientation="horizontal"
        icon="i-lucide-circle-alert"
        :title="t('admin.dashboard.failedToLoad')"
      >
        <template #actions>
          <UButton color="neutral" variant="outline" size="sm" @click="loadDashboardOverview(true)">
            {{ t('common.refresh') }}
          </UButton>
        </template>
      </UAlert>

      <template v-else-if="stats">
        <ReportStatus data-testid="admin-dashboard-overview-status" :failed="dashboardError" :loading="loading" stale @retry="loadDashboardOverview(true)" />
        <!-- Active selected range indicator so mobile & desktop immediately reflect range switches above the fold -->
        <div
          v-if="rangeSelected"
          class="flex flex-wrap items-center justify-between gap-2 rounded-lg bg-elevated/60 px-3 py-2 text-xs text-muted ring-1 ring-inset ring-default"
          data-testid="admin-dashboard-range-banner"
        >
          <div class="flex min-w-0 flex-wrap items-center gap-2">
            <UIcon
              :name="chartsLoading ? 'i-lucide-loader-circle' : 'i-lucide-calendar-range'"
              :class="['size-3.5 shrink-0 text-primary', chartsLoading ? 'animate-spin motion-reduce:animate-none' : '']"
              aria-hidden="true"
            />
            <span class="font-medium text-highlighted">{{ t('admin.dashboard.selectedRange') }}</span>
            <span class="tabular-nums text-toned">{{ formattedSelectedRange }}</span>
            <UBadge v-if="selectedPresetLabel" color="primary" variant="subtle" size="xs">{{ selectedPresetLabel }}</UBadge>
          </div>
          <UButton
            color="neutral"
            variant="ghost"
            size="xs"
            icon="i-lucide-rotate-ccw"
            data-testid="admin-dashboard-range-reset"
            @click="resetToDefaultRange"
          >
            {{ t('admin.dashboard.resetRange') }}
          </UButton>
        </div>

        <!-- Stats: two rows of four, joined matte-carbon KPI grid -->
        <UPageGrid :class="statGridClass">
          <DashboardStat icon="i-lucide-key-round" :title="t('admin.dashboard.apiKeys')" :value="formatNumber(stats.total_api_keys)" :class="corner(0)">
            <template #badge>
              <UBadge color="success" variant="subtle" size="xs">{{ stats.active_api_keys }} {{ t('common.active') }}</UBadge>
            </template>
          </DashboardStat>
          <DashboardStat
            icon="i-lucide-server"
            :title="t('admin.dashboard.accounts')"
            :value="formatNumber(stats.total_accounts)"
            :tone="accountPoolTone"
            :class="corner(1)"
          >
            <template #badge>
              <UBadge color="success" variant="subtle" size="xs">{{ stats.normal_accounts }} {{ t('common.active') }}</UBadge>
              <button
                v-if="stats.error_accounts > 0 && !authStore.isAdminObserver"
                type="button"
                class="inline-flex cursor-pointer"
                data-testid="admin-dashboard-error-accounts-link"
                @click="goToAccountsStatus('error')"
              >
                <UBadge color="error" variant="subtle" size="xs">{{ stats.error_accounts }} {{ t('common.error') }}</UBadge>
              </button>
              <UBadge v-else-if="stats.error_accounts > 0" color="error" variant="subtle" size="xs">{{ stats.error_accounts }} {{ t('common.error') }}</UBadge>
              <button
                v-if="stats.ratelimit_accounts > 0 && !authStore.isAdminObserver"
                type="button"
                class="inline-flex cursor-pointer"
                data-testid="admin-dashboard-ratelimit-accounts-link"
                @click="goToAccountsStatus('rate_limited')"
              >
                <UBadge color="warning" variant="subtle" size="xs">{{ stats.ratelimit_accounts }} {{ t('opsCenter.rateLimited') }}</UBadge>
              </button>
              <UBadge v-else-if="stats.ratelimit_accounts > 0" color="warning" variant="subtle" size="xs">{{ stats.ratelimit_accounts }} {{ t('opsCenter.rateLimited') }}</UBadge>
              <button
                v-if="stats.overload_accounts > 0 && !authStore.isAdminObserver"
                type="button"
                class="inline-flex cursor-pointer"
                data-testid="admin-dashboard-overload-accounts-link"
                @click="goToAccountsStatus('overloaded')"
              >
                <UBadge color="warning" variant="subtle" size="xs">{{ stats.overload_accounts }} {{ t('opsCenter.overloaded') }}</UBadge>
              </button>
              <UBadge v-else-if="stats.overload_accounts > 0" color="warning" variant="subtle" size="xs">{{ stats.overload_accounts }} {{ t('opsCenter.overloaded') }}</UBadge>
            </template>
            <template v-if="stats.total_accounts > 0" #sub>
              <div class="flex items-center gap-2 pt-0.5">
                <span class="h-1.5 flex-1 overflow-hidden rounded-full bg-elevated">
                  <span
                    class="block h-full rounded-full transition-[width] duration-300"
                    :class="accountHealthBarClass"
                    :style="{ width: `${accountHealthRate}%` }"
                  />
                </span>
                <span class="shrink-0 font-medium" :class="accountHealthTextClass">
                  {{ accountPoolHealthy ? t('dashboard.adminWorkbench.accountPoolHealthy') : t('dashboard.adminWorkbench.accountPoolHealthRate', { rate: accountHealthRate }) }}
                </span>
              </div>
            </template>
          </DashboardStat>

          <DashboardStat
            icon="i-lucide-chart-column"
            :title="rangeSelected ? t('admin.dashboard.rangeRequests') : t('admin.dashboard.todayRequests')"
            :class="corner(2)"
            data-testid="admin-stat-requests"
          >
            <template #value>
              <span
                v-if="rangeSelected && rangeKpiLoading"
                class="inline-block h-6 w-16 animate-pulse motion-reduce:animate-none rounded bg-elevated align-middle"
                aria-hidden="true"
              />
              <template v-else-if="rangeSelected">
                {{ rangeSummary ? formatNumber(rangeSummary.requests) : '-' }}
              </template>
              <template v-else>
                {{ formatNumber(stats.today_requests) }}
              </template>
            </template>
            <template v-if="rangeSelected" #badge>
              <UBadge color="primary" variant="subtle" size="xs">{{ selectedRangeShortLabel }}</UBadge>
            </template>
            <template #sub>
              <div v-if="rangeSelected" class="flex flex-wrap items-center gap-x-2.5 gap-y-0.5">
                <span>{{ t('admin.dashboard.todayShort') }}: <span class="font-medium text-toned">{{ formatNumber(stats.today_requests) }}</span></span>
                <span>{{ t('common.total') }}: <span class="font-medium text-highlighted">{{ formatNumber(stats.total_requests) }}</span></span>
              </div>
              <template v-else>
                {{ t('common.total') }}: <span class="font-medium text-highlighted">{{ formatNumber(stats.total_requests) }}</span>
              </template>
            </template>
          </DashboardStat>
          <DashboardStat icon="i-lucide-users" :title="t('admin.dashboard.users')" :value="formatNumber(stats.total_users)" :class="corner(3)">
            <template #badge>
              <UBadge :color="stats.today_new_users > 0 ? 'success' : 'neutral'" variant="subtle" size="xs" :title="t('admin.dashboard.newUsersToday')">+{{ stats.today_new_users }}</UBadge>
            </template>
            <template v-if="stats.active_users > 0" #sub>
              {{ t('admin.dashboard.activeUsers') }}: <span class="font-medium text-highlighted">{{ formatNumber(stats.active_users) }}</span>
            </template>
          </DashboardStat>

          <DashboardStat
            icon="i-lucide-box"
            :title="rangeSelected ? t('admin.dashboard.rangeTokens') : t('admin.dashboard.todayTokens')"
            :class="corner(4)"
            data-testid="admin-stat-tokens"
          >
            <template #value>
              <span
                v-if="rangeSelected && rangeKpiLoading"
                class="inline-block h-6 w-20 animate-pulse motion-reduce:animate-none rounded bg-elevated align-middle"
                aria-hidden="true"
              />
              <template v-else-if="rangeSelected">
                {{ rangeSummary ? formatTokens(rangeSummary.total_tokens) : '-' }}
              </template>
              <template v-else>
                {{ formatTokens(stats.today_tokens) }}
              </template>
            </template>
            <template v-if="rangeSelected" #badge>
              <UBadge color="primary" variant="subtle" size="xs">{{ selectedRangeShortLabel }}</UBadge>
            </template>
            <template #sub>
              <template v-if="rangeSelected">
                <div v-if="rangeSummary" class="flex flex-wrap items-center gap-x-2.5 gap-y-1">
                  <span class="inline-flex items-baseline gap-1">{{ t('admin.dashboard.actual') }} <span class="font-medium text-highlighted">${{ formatCost(rangeSummary.actual_cost) }}</span></span>
                  <span class="inline-flex items-baseline gap-1">{{ t('admin.dashboard.accountCost') }} <span class="font-medium text-toned">{{ rangeSummary.account_cost === undefined ? '-' : '$' + formatCost(rangeSummary.account_cost) }}</span></span>
                  <span class="inline-flex items-baseline gap-1 text-dimmed">{{ t('admin.dashboard.standard') }} ${{ formatCost(rangeSummary.cost) }}</span>
                </div>
                <div v-else class="text-dimmed">-</div>
              </template>
              <div v-else class="flex flex-wrap items-center gap-x-2.5 gap-y-1">
                <span class="inline-flex items-baseline gap-1">{{ t('admin.dashboard.actual') }} <span class="font-medium text-highlighted">${{ formatCost(stats.today_actual_cost) }}</span></span>
                <span class="inline-flex items-baseline gap-1">{{ t('admin.dashboard.accountCost') }} <span class="font-medium text-toned">${{ formatCost(stats.today_account_cost) }}</span></span>
                <span class="inline-flex items-baseline gap-1 text-dimmed">{{ t('admin.dashboard.standard') }} ${{ formatCost(stats.today_cost) }}</span>
              </div>
            </template>
          </DashboardStat>

          <DashboardStat icon="i-lucide-database" :title="t('admin.dashboard.totalTokens')" :value="formatTokens(stats.total_tokens)" :class="corner(5)">
            <template #sub>
              <div class="flex flex-wrap items-center gap-x-2.5 gap-y-1">
                <span class="inline-flex items-baseline gap-1">{{ t('admin.dashboard.actual') }} <span class="font-medium text-highlighted">${{ formatCost(stats.total_actual_cost) }}</span></span>
                <span class="inline-flex items-baseline gap-1">{{ t('admin.dashboard.accountCost') }} <span class="font-medium text-toned">${{ formatCost(stats.total_account_cost) }}</span></span>
                <span class="inline-flex items-baseline gap-1 text-dimmed">{{ t('admin.dashboard.standard') }} ${{ formatCost(stats.total_cost) }}</span>
              </div>
            </template>
          </DashboardStat>

          <DashboardStat icon="i-lucide-zap" :title="t('admin.dashboard.performance')" :class="corner(6)">
            <template #value>{{ formatTokens(stats.rpm) }} <span class="text-sm font-normal text-muted">RPM</span></template>
            <template #sub>
              <div class="flex flex-wrap items-center gap-x-2 gap-y-0.5">
                <span><span class="font-medium text-highlighted">{{ formatTokens(stats.tpm) }}</span> TPM</span>
                <span v-if="stats.average_duration_ms > 0" class="text-dimmed">· {{ formatDuration(stats.average_duration_ms) }}</span>
              </div>
            </template>
          </DashboardStat>
          <!-- 余额卡：上面是有余额用户的总余额，下面是这些用户的数量。 -->
          <DashboardStat icon="i-lucide-wallet" :title="t('admin.dashboard.usersWithBalance')" :value="formatCost(stats.users_with_balance_total)" :class="corner(7)">
            <template #sub><span class="font-medium text-toned">{{ stats.users_with_balance }}</span> {{ t('admin.dashboard.usersWithBalanceUnit') }}</template>
          </DashboardStat>
        </UPageGrid>

        <!-- Quick Management Command Grid -->
        <section v-if="quickLinks.length" class="space-y-2.5" :aria-label="t('admin.dashboard.quickActions')" data-testid="admin-quick-actions">
          <div class="flex flex-wrap items-baseline justify-between gap-2 px-0.5">
            <h2 class="text-[11px] font-medium tracking-[0.04em] uppercase text-muted">
              {{ t('admin.dashboard.quickActions') }}
            </h2>
            <span class="hidden text-xs text-dimmed sm:inline">
              {{ t('dashboard.adminWorkbench.quickHint') }}
            </span>
          </div>
          <DashboardQuickLinks :items="quickLinks" :label="t('admin.dashboard.quickActions')" />
        </section>

        <!-- #1237/#1236: Cached Upstream Balance & Anomalies Summary (non-observer admins only) -->
        <section
          v-if="showUpstreamBalanceCard && upstreamOverview"
          class="rounded-xl bg-default p-4 ring-1 ring-default sm:p-5"
          data-testid="admin-dashboard-upstream-balance"
          :aria-label="t('admin.dashboard.upstreamBalance.title')"
        >
          <div class="flex flex-wrap items-start justify-between gap-3">
            <div class="min-w-0">
              <div class="flex flex-wrap items-center gap-2">
                <UIcon name="i-lucide-wallet" class="size-4 shrink-0 text-primary" aria-hidden="true" />
                <h2 class="text-sm font-semibold text-highlighted">
                  {{ t('admin.dashboard.upstreamBalance.title') }}
                </h2>
                <UBadge color="neutral" variant="subtle" size="xs" class="tabular-nums">
                  {{ t('admin.dashboard.upstreamBalance.withBalanceCount', { count: upstreamOverview.with_balance }) }}
                </UBadge>
                <UBadge
                  v-if="upstreamOverview.unique_wallets != null && upstreamOverview.unique_wallets > 0 && upstreamOverview.unique_wallets < upstreamOverview.with_balance"
                  color="primary"
                  variant="subtle"
                  size="xs"
                  class="tabular-nums"
                  data-testid="admin-dashboard-upstream-unique-badge"
                >
                  {{ t('admin.dashboard.upstreamBalance.uniqueUpstreamsCount', { count: upstreamOverview.unique_wallets }) }}
                </UBadge>
              </div>
              <p class="mt-0.5 text-xs text-muted">
                {{ t('admin.dashboard.upstreamBalance.subtitle') }}
              </p>
            </div>
            <div class="flex flex-wrap items-center gap-2">
              <UButton
                v-if="upstreamOverview.failed > 0 || upstreamOverview.open_alerts > 0 || upstreamOverview.rate_changes_24h > 0"
                size="xs"
                color="error"
                variant="soft"
                trailing-icon="i-lucide-arrow-right"
                :to="{ path: '/admin/accounts', query: { status: 'anomalous' } }"
                data-testid="admin-dashboard-upstream-anomalies-btn"
              >
                {{ t('admin.dashboard.upstreamBalance.viewAnomalies') }}
              </UButton>
              <UButton
                size="xs"
                color="primary"
                variant="soft"
                trailing-icon="i-lucide-arrow-right"
                :to="{ path: '/admin/accounts', query: { has_upstream_balance: '1' } }"
                data-testid="admin-dashboard-upstream-accounts-btn"
              >
                {{ t('admin.dashboard.upstreamBalance.viewAccounts') }}
              </UButton>
              <UButton
                size="xs"
                color="neutral"
                variant="outline"
                trailing-icon="i-lucide-external-link"
                to="/admin/upstream-monitor"
                data-testid="admin-dashboard-upstream-monitor-btn"
              >
                {{ t('admin.dashboard.upstreamBalance.viewMonitor') }}
              </UButton>
            </div>
          </div>

          <div
            v-if="upstreamOverview.currencies.length > 0"
            class="mt-3 grid grid-cols-2 gap-2.5 sm:grid-cols-4"
            data-testid="admin-dashboard-upstream-currencies"
          >
            <RouterLink
              v-for="item in upstreamOverview.currencies"
              :key="item.unit"
              :to="{ path: '/admin/accounts', query: { has_upstream_balance: '1' } }"
              class="flex min-w-0 flex-col rounded-lg bg-elevated/60 px-3 py-2.5 ring-1 ring-inset ring-default transition-colors hover:bg-elevated"
            >
              <span class="text-[11px] font-medium uppercase tracking-wide text-muted">{{ item.unit || 'USD' }}</span>
              <span class="mt-0.5 text-base font-semibold tabular-nums text-highlighted">
                {{ formatUpstreamCurrency(item.unit, item.total) }}
              </span>
              <span class="mt-0.5 text-[11px] tabular-nums text-muted">
                {{ item.unique_wallets != null && item.unique_wallets > 0 && item.unique_wallets < item.accounts
                  ? t('admin.dashboard.upstreamBalance.dedupedBalanceCount', { upstreams: item.unique_wallets, accounts: item.accounts })
                  : t('admin.dashboard.upstreamBalance.withBalanceCount', { count: item.accounts }) }}
              </span>
            </RouterLink>
          </div>
          <p v-else class="mt-3 text-xs text-muted">
            {{ t('admin.dashboard.upstreamBalance.noBalanceData') }}
          </p>

          <div class="mt-3 flex flex-wrap items-center gap-1.5">
            <UBadge color="success" variant="subtle" size="xs" class="tabular-nums">
              {{ t('admin.dashboard.upstreamBalance.healthyCount', { count: upstreamOverview.healthy }) }}
            </UBadge>
            <UBadge v-if="upstreamOverview.stale > 0" color="warning" variant="subtle" size="xs" class="tabular-nums">
              {{ t('admin.dashboard.upstreamBalance.staleCount', { count: upstreamOverview.stale }) }}
            </UBadge>
            <RouterLink
              v-if="upstreamOverview.failed > 0"
              :to="{ path: '/admin/accounts', query: { status: 'rate_probe_failed' } }"
              class="inline-flex"
            >
              <UBadge color="error" variant="subtle" size="xs" class="tabular-nums">
                {{ t('admin.dashboard.upstreamBalance.failedCount', { count: upstreamOverview.failed }) }}
              </UBadge>
            </RouterLink>
            <RouterLink
              v-if="upstreamOverview.open_alerts > 0"
              to="/admin/upstream-monitor"
              class="inline-flex"
            >
              <UBadge color="error" variant="subtle" size="xs" class="tabular-nums">
                {{ t('admin.dashboard.upstreamBalance.openAlertsCount', { count: upstreamOverview.open_alerts }) }}
              </UBadge>
            </RouterLink>
            <RouterLink
              v-if="upstreamOverview.rate_changes_24h > 0"
              to="/admin/upstream-monitor"
              class="inline-flex"
            >
              <UBadge color="warning" variant="subtle" size="xs" class="tabular-nums">
                {{ t('admin.dashboard.upstreamBalance.rateChanges24h', { count: upstreamOverview.rate_changes_24h }) }}
              </UBadge>
            </RouterLink>
          </div>
        </section>

      </template>

      <!-- Charts: trend first (HomeChart), then the model table, then the per-user trend -->
      <DashboardChartCard
        class="admin-trend-card"
        :title="t('admin.dashboard.tokenUsageTrend')"
        :value="trendData ? formatTokens(trendTotalTokens) : '-'"
      >
        <template #subtitle>
          <span class="tabular-nums">{{ formattedSelectedRange }}</span>
        </template>
        <div class="admin-chart-body px-2 pb-2 pt-4 sm:px-4">
          <ReportStatus
            v-if="trendFailed || (trendData && trendLoading)"
            data-testid="admin-dashboard-trend-status"
            :failed="trendFailed"
            :loading="trendLoading"
            :stale="Boolean(trendData)"
            :message="t('admin.dashboard.failedToLoad')"
            @retry="loadTokenTrend(true)"
          />
          <TokenUsageTrend v-if="trendData || trendLoading" bare :trend-data="trendData ?? []" :loading="trendLoading && !trendData" />
        </div>
      </DashboardChartCard>

      <ModelDistributionChart
        class="admin-model-card"
        :model-stats="modelStats ?? []"
        :enable-ranking-view="true"
        :ranking-items="ranking?.ranking"
        :ranking-total-actual-cost="ranking?.total_actual_cost"
        :ranking-total-requests="ranking?.total_requests"
        :ranking-total-tokens="ranking?.total_tokens"
        :loading="modelsLoading && !modelStats"
        :model-stats-error="modelsFailed && !modelStats"
        :ranking-loading="rankingLoading && !ranking"
        :ranking-error="rankingFailed && !ranking"
        :ranking-ready="ranking !== undefined"
        :start-date="startDate"
        :end-date="endDate"
        @view-change="onDistributionViewChange"
        @ranking-click="goToUserUsage"
      >
        <template #report-status="{ view }">
          <ReportStatus
            v-if="view === 'model_distribution' && (modelsFailed || (modelStats && modelsLoading))"
            data-testid="admin-dashboard-model-status"
            :failed="modelsFailed"
            :loading="modelsLoading"
            :stale="Boolean(modelStats)"
            :message="t('admin.dashboard.failedToLoad')"
            @retry="loadModels(true)"
          />
          <ReportStatus
            v-else-if="view === 'spending_ranking' && (rankingFailed || (ranking && rankingLoading))"
            data-testid="admin-dashboard-ranking-status"
            :failed="rankingFailed"
            :loading="rankingLoading"
            :stale="Boolean(ranking)"
            :message="t('admin.dashboard.failedToLoad')"
            @retry="loadUserSpendingRanking(true)"
          />
        </template>
      </ModelDistributionChart>

      <!-- User Usage Trend (Top 12) -->
      <DashboardChartCard
        data-testid="admin-dashboard-user-trend"
        :title="`${t('admin.dashboard.recentUsage')} (Top 12)`"
        :value="userTrend ? formatTokens(userTrendTotalTokens) : '-'"
      >
        <template #subtitle>
          <span class="tabular-nums">{{ formattedSelectedRange }}</span>
        </template>
        <div class="px-2 pb-2 pt-4 sm:px-4">
          <ReportStatus
            v-if="userTrendFailed || (userTrend && userTrendLoading)"
            data-testid="admin-dashboard-user-trend-status"
            :failed="userTrendFailed"
            :loading="userTrendLoading"
            :stale="Boolean(userTrend)"
            :message="t('admin.dashboard.failedToLoad')"
            @retry="loadUsersTrend(true)"
          />
          <div v-if="userTrend || userTrendLoading" class="h-60">
            <div v-if="userTrendLoading && !userTrend" class="h-full w-full animate-pulse motion-reduce:animate-none rounded-lg bg-elevated/60 ring ring-default" role="status" :aria-label="t('common.loading')"></div>
            <Line v-else-if="userTrendChartData" :data="userTrendChartData" :options="lineOptions" />
            <div v-else class="flex h-full items-center justify-center text-sm text-muted">
              {{ t('admin.dashboard.noDataAvailable') }}
            </div>
          </div>
        </div>
      </DashboardChartCard>
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import { ref, shallowRef, computed, watch, onMounted, onUnmounted, onScopeDispose } from 'vue'
import ReportStatus from '@/components/common/ReportStatus.vue'
import { isReportCanceled, lastDayRange } from '@/utils/adminReport'
import { useI18n } from 'vue-i18n'
import { RouterLink, useRouter } from 'vue-router'

const { t } = useI18n()
import { adminAPI } from '@/api/admin'
import type { DashboardSnapshotV2Response } from '@/api/admin/dashboard'
import { getOverview as getUpstreamMonitorOverview, type UpstreamMonitorOverview } from '@/api/admin/upstreamMonitor'
import type {
  DashboardStats,
  UserUsageTrendPoint,
  UserSpendingRankingItem
} from '@/types'
import AppLayout from '@/components/layout/AppLayout.vue'
import ModelDistributionChart from '@/components/charts/ModelDistributionChart.vue'
import TokenUsageTrend from '@/components/charts/TokenUsageTrend.vue'
import DashboardToolbar from '@/components/dashboard/DashboardToolbar.vue'
import DashboardStat from '@/components/dashboard/DashboardStat.vue'
import DashboardChartCard from '@/components/dashboard/DashboardChartCard.vue'
import DashboardQuickLinks from '@/components/dashboard/DashboardQuickLinks.vue'
import { statCorners, statGridClass, type DashboardQuickLink } from '@/components/dashboard/dashboardUi'
import { useBatchImageAccess } from '@/composables/useBatchImageAccess'
import { chartTooltipStyle, useChartTheme } from '@/components/charts/chartTheme'
import { useAuthStore } from '@/stores/auth'
import { useAdminSettingsStore } from '@/stores/adminSettings'
import { useTicketNotificationStore } from '@/stores/ticketNotifications'
import { FeatureFlags, isFeatureFlagEnabled } from '@/utils/featureFlags'
import { getViewCache, getViewCacheGeneration, isViewCacheGenerationCurrent, setViewCache } from '@/utils/viewCache'
import { useDelayedLoading } from '@/composables/useDelayedLoading'

import {
  Chart as ChartJS,
  CategoryScale,
  LinearScale,
  PointElement,
  LineElement,
  Tooltip,
  Legend,
  Filler
} from 'chart.js'
import { Line } from 'vue-chartjs'

// Register Chart.js components
ChartJS.register(
  CategoryScale,
  LinearScale,
  PointElement,
  LineElement,
  Tooltip,
  Legend,
  Filler
)

const router = useRouter()
const authStore = useAuthStore()
const adminSettingsStore = useAdminSettingsStore()
const ticketNotificationStore = useTicketNotificationStore()
const { canUseBatchImage, refreshBatchImageAccess } = useBatchImageAccess()
interface AdminDashboardCache {
  stats: DashboardStats
  upstreamOverview?: UpstreamMonitorOverview | null
}

const DASHBOARD_CACHE_KEY = 'admin:dashboard:init'

// Date range
const toolbarRef = ref<InstanceType<typeof DashboardToolbar> | null>(null)
const granularity = ref<'day' | 'hour'>('hour')
const defaultRange = lastDayRange()
const startDate = ref(defaultRange.start)
const endDate = ref(defaultRange.end)
const rangeSelected = ref(false)
const selectedPreset = ref<string | null>('last24Hours')
const rangeKey = () => `${startDate.value}|${endDate.value}`
const trendRangeKey = () => `${rangeKey()}|${granularity.value}`

const cachedDashboard = getViewCache<AdminDashboardCache>(DASHBOARD_CACHE_KEY)

const stats = ref<DashboardStats | null>(cachedDashboard?.stats ?? null)
const upstreamOverview = ref<UpstreamMonitorOverview | null>(
  authStore.isAdminObserver ? null : (cachedDashboard?.upstreamOverview ?? null)
)
const showUpstreamBalanceCard = computed(() => {
  if (authStore.isAdminObserver || !upstreamOverview.value) return false
  const ov = upstreamOverview.value
  return (
    ov.with_balance > 0 ||
    ov.currencies.length > 0 ||
    ov.failed > 0 ||
    ov.stale > 0 ||
    ov.open_alerts > 0 ||
    ov.rate_changes_24h > 0
  )
})
const upstreamRefreshing = ref(false)
const loading = ref(false)
const dashboardError = ref(false)
const rankingVisible = ref(false)
const rankingNeedsRefresh = ref(false)

const chartsLoading = computed(() => trendLoading.value || modelsLoading.value)
const isDashboardRefreshing = computed(
  () => upstreamRefreshing.value || loading.value || chartsLoading.value || userTrendLoading.value ||
    (rankingVisible.value && rankingLoading.value)
)
const rangeKpiLoading = computed(() => chartsLoading.value && !rangeSummary.value)

const PRESET_LABEL_KEYS: Record<string, string> = {
  today: 'dates.today',
  yesterday: 'dates.yesterday',
  last24Hours: 'dates.last24Hours',
  '7days': 'dates.last7Days',
  '14days': 'dates.last14Days',
  '30days': 'dates.last30Days',
  thisMonth: 'dates.thisMonth',
  lastMonth: 'dates.lastMonth'
}

const selectedPresetLabel = computed(() => {
  const key = selectedPreset.value ? PRESET_LABEL_KEYS[selectedPreset.value] : ''
  return key ? t(key) : ''
})

const formattedSelectedRange = computed(() => {
  if (!startDate.value && !endDate.value) return ''
  if (startDate.value === endDate.value) return startDate.value
  return `${startDate.value} ~ ${endDate.value}`
})

const formatCompactDate = (value: string): string => {
  const match = /^\d{4}-(\d{2})-(\d{2})/.exec(value || '')
  return match ? `${match[1]}/${match[2]}` : value
}

const selectedRangeShortLabel = computed(() => {
  if (selectedPresetLabel.value) return selectedPresetLabel.value
  if (!startDate.value && !endDate.value) return ''
  if (startDate.value === endDate.value) return formatCompactDate(startDate.value)
  return `${formatCompactDate(startDate.value)}-${formatCompactDate(endDate.value)}`
})

const showInitialSkeleton = useDelayedLoading(loading, {
  delayMs: 180,
  hasData: () => Boolean(stats.value)
})
let overviewRequest: AbortController | undefined
let upstreamOverviewSeq = 0
const rankingLimit = 12

function persistDashboardOverview(cacheGen: number) {
  if (!stats.value) return
  setViewCache<AdminDashboardCache>(DASHBOARD_CACHE_KEY, {
    stats: stats.value,
    upstreamOverview: authStore.isAdminObserver ? null : upstreamOverview.value
  }, { generation: cacheGen })
}

function useDashboardReport<T>(
  name: string,
  scopeKey: () => string,
  fetchReport: (signal: AbortSignal, refresh: boolean) => Promise<T>
) {
  const cacheKey = `admin:dashboard:report:${name}`
  const result = shallowRef(getViewCache<{ range: string; data: T }>(cacheKey))
  const pending = shallowRef<{ range: string; controller: AbortController }>()
  const failedRange = ref<string>()
  const data = computed(() => result.value?.range === scopeKey() ? result.value.data : undefined)
  const loading = computed(() => pending.value?.range === scopeKey())
  const failed = computed(() => failedRange.value === scopeKey())

  function cancel() {
    pending.value?.controller.abort()
    pending.value = undefined
  }

  async function load(refresh = false) {
    cancel()
    const controller = new AbortController()
    const { signal } = controller
    const range = scopeKey()
    const cacheGen = getViewCacheGeneration()
    const current = () => !signal.aborted && range === scopeKey() && isViewCacheGenerationCurrent(cacheGen)
    pending.value = { range, controller }
    try {
      const data = await fetchReport(signal, refresh)
      if (!current()) return
      result.value = { range, data }
      failedRange.value = undefined
      setViewCache(cacheKey, result.value, { generation: cacheGen })
    } catch (error) {
      if (!current() || isReportCanceled(error)) return
      failedRange.value = range
      console.error(`Error loading dashboard ${name}:`, error)
    } finally {
      if (pending.value?.controller === controller) pending.value = undefined
    }
  }

  onScopeDispose(cancel)
  return { data, loading, failed, load, cancel }
}

function reportDates(refresh: boolean) {
  return { start_date: startDate.value, end_date: endDate.value, ...(refresh ? { refresh: true } : {}) }
}

async function snapshotSeries<Key extends 'trend' | 'models'>(field: Key, signal: AbortSignal, refresh: boolean) {
  // Snapshot queries preserve the exact window and can omit an empty series.
  const response: DashboardSnapshotV2Response = await adminAPI.dashboard.getSnapshotV2({
    ...reportDates(refresh),
    granularity: granularity.value,
    signal,
    include_stats: false,
    include_trend: field === 'trend',
    include_model_stats: field === 'models',
    include_group_stats: false,
    include_users_trend: false
  })
  const series = response[field]
  if (series === undefined && typeof response.generated_at === 'string') return []
  if (!Array.isArray(series)) throw new Error('Invalid dashboard snapshot series')
  return series
}

const { data: trendData, loading: trendLoading, failed: trendFailed, load: loadTokenTrend } =
  useDashboardReport('trend', trendRangeKey, (signal, refresh) => snapshotSeries('trend', signal, refresh))
const { data: modelStats, loading: modelsLoading, failed: modelsFailed, load: loadModels } =
  useDashboardReport('models', rangeKey, (signal, refresh) => snapshotSeries('models', signal, refresh))
const { data: userTrend, loading: userTrendLoading, failed: userTrendFailed, load: loadUsersTrend } =
  useDashboardReport('users-trend', trendRangeKey, async (signal, refresh) => {
    const { trend } = await adminAPI.dashboard.getUserUsageTrend({
      ...reportDates(refresh), granularity: granularity.value, limit: rankingLimit, signal
    })
    if (!Array.isArray(trend)) throw new Error('Invalid dashboard user trend')
    return trend
  })
const { data: ranking, loading: rankingLoading, failed: rankingFailed, load: loadUserSpendingRanking, cancel: cancelRanking } =
  useDashboardReport('users-ranking', rangeKey, async (signal, refresh) => {
    const response = await adminAPI.dashboard.getUserSpendingRanking({
      ...reportDates(refresh), limit: rankingLimit, signal
    })
    if (!Array.isArray(response.ranking) || !Number.isFinite(response.total_actual_cost) ||
      !Number.isFinite(response.total_requests) || !Number.isFinite(response.total_tokens)) {
      throw new Error('Invalid dashboard spending ranking')
    }
    return response
  })

function onDistributionViewChange(view: 'model_distribution' | 'spending_ranking') {
  rankingVisible.value = view === 'spending_ranking'
  if (!rankingVisible.value || rankingLoading.value) return
  const refresh = rankingNeedsRefresh.value
  if (!refresh && (ranking.value || rankingFailed.value)) return
  rankingNeedsRefresh.value = false
  void loadUserSpendingRanking(refresh)
}

watch(rangeKey, cancelRanking, { flush: 'sync' })

function reloadRankingForScope(forceRefresh = false) {
  if (!rankingVisible.value) {
    if (forceRefresh) {
      cancelRanking()
      rankingNeedsRefresh.value = true
    }
    return
  }
  if (rankingLoading.value) return
  rankingNeedsRefresh.value = false
  void loadUserSpendingRanking(forceRefresh)
}

// Granularity options for the toolbar select
const granularityOptions = computed(() => [
  { value: 'day', label: t('admin.dashboard.day') },
  { value: 'hour', label: t('admin.dashboard.hour') }
])

const setGranularity = (value: string) => {
  granularity.value = value === 'day' ? 'day' : 'hour'
}

// Eight stat tiles, two rows of four
const corner = (index: number) => statCorners(index, 8)

const accountHealthRate = computed(() => {
  const total = toFiniteNumber(stats.value?.total_accounts)
  if (total <= 0) return 0
  const normal = toFiniteNumber(stats.value?.normal_accounts)
  return Math.min(100, Math.max(0, Math.round((normal / total) * 100)))
})

const accountPoolHealthy = computed(() => {
  const s = stats.value
  if (!s || s.total_accounts <= 0) return false
  return s.error_accounts === 0 && s.ratelimit_accounts === 0 && s.overload_accounts === 0 && s.normal_accounts >= s.total_accounts
})

const accountPoolTone = computed<'default' | 'success' | 'warning' | 'error'>(() => {
  const s = stats.value
  if (!s || s.total_accounts <= 0) return 'default'
  if (s.error_accounts > 0) return 'error'
  if (s.ratelimit_accounts > 0 || s.overload_accounts > 0) return 'warning'
  return 'success'
})

const accountHealthBarClass = computed(() => {
  if (accountPoolTone.value === 'error') return 'bg-error'
  if (accountPoolTone.value === 'warning') return 'bg-warning'
  return 'bg-success'
})

const accountHealthTextClass = computed(() => {
  if (accountPoolTone.value === 'error') return 'text-error'
  if (accountPoolTone.value === 'warning') return 'text-warning'
  return 'text-success'
})

const quickLinks = computed<DashboardQuickLink[]>(() => {
  if (authStore.isAdminObserver) {
    return [
      {
        label: t('dashboard.adminWorkbench.usageTitle'),
        description: t('dashboard.adminWorkbench.usageDesc'),
        to: '/admin/usage',
        icon: 'i-lucide-chart-column',
      },
    ]
  }

  const links: DashboardQuickLink[] = []
  if (!authStore.isSimpleMode) {
    links.push({
      label: t('dashboard.adminWorkbench.usersTitle'),
      description: t('admin.dashboard.viewUserAccounts'),
      to: '/admin/users',
      icon: 'i-lucide-users',
    })
  }

  const errorAccounts = stats.value?.error_accounts ?? 0
  links.push(
    {
      label: t('dashboard.adminWorkbench.accountsTitle'),
      description: t('admin.dashboard.configureAiAccounts'),
      to: '/admin/accounts',
      icon: 'i-lucide-server',
      ...(errorAccounts > 0
        ? { badge: t('dashboard.adminWorkbench.accountsErrorsBadge', { count: errorAccounts }), badgeColor: 'error' as const }
        : {}),
    },
    {
      label: t('dashboard.adminWorkbench.groupsTitle'),
      description: t('admin.dashboard.groupPricingDesc'),
      to: '/admin/groups',
      icon: 'i-lucide-layout-grid',
    },
    {
      label: t('dashboard.adminWorkbench.opsCenterTitle'),
      description: t('dashboard.adminWorkbench.opsCenterDesc'),
      to: '/admin/ops-center',
      icon: 'i-lucide-gauge',
    },
  )

  const paymentEnabled = authStore.isDelegatedAdmin
    ? isFeatureFlagEnabled(FeatureFlags.payment)
    : adminSettingsStore.paymentEnabled
  if (!authStore.isSimpleMode && paymentEnabled) {
    links.push({
      label: t('dashboard.adminWorkbench.ordersTitle'),
      description: t('dashboard.adminWorkbench.ordersDesc'),
      to: '/admin/orders',
      icon: 'i-lucide-receipt-text',
    })
  }

  const unreadTickets = ticketNotificationStore.unreadFor('admin') ?? 0
  links.push({
    label: t('dashboard.adminWorkbench.ticketsTitle'),
    description: t('dashboard.adminWorkbench.ticketsDesc'),
    to: '/admin/tickets',
    icon: 'i-lucide-life-buoy',
    ...(unreadTickets > 0
      ? { badge: unreadTickets > 99 ? '99+' : unreadTickets, badgeColor: 'warning' as const }
      : {}),
  })

  if (authStore.isAdmin && !authStore.isDelegatedAdmin) {
    links.push({
      label: t('dashboard.adminWorkbench.settingsTitle'),
      description: t('admin.dashboard.configureSystem'),
      to: '/admin/settings',
      icon: 'i-lucide-sliders-horizontal',
    })
  }

  if (canUseBatchImage.value) {
    links.push({
      label: t('admin.dashboard.batchImage'),
      description: t('admin.dashboard.batchImageDesc'),
      to: '/batch-image',
      icon: 'i-lucide-sparkles',
    })
  }

  return links
})

// Chart header numbers: tokens over the chosen range
const trendTotalTokens = computed(() =>
  trendData.value?.reduce((sum, point) => sum + toFiniteNumber(point.total_tokens), 0)
)
const userTrendTotalTokens = computed(() =>
  userTrend.value?.reduce((sum, point) => sum + toFiniteNumber(point.tokens), 0)
)

// Either series can supply the range totals. Only model stats include account cost.
const rangeSummary = computed(() => {
  const source = trendData.value?.length ? trendData.value : modelStats.value ?? trendData.value
  if (!source) return undefined
  return {
    requests: source.reduce((sum, item) => sum + toFiniteNumber(item.requests), 0),
    total_tokens: source.reduce((sum, item) => sum + toFiniteNumber(item.total_tokens), 0),
    cost: source.reduce((sum, item) => sum + toFiniteNumber(item.cost), 0),
    actual_cost: source.reduce((sum, item) => sum + toFiniteNumber(item.actual_cost), 0),
    account_cost: modelStats.value?.reduce((sum, item) => sum + toFiniteNumber(item.account_cost), 0)
  }
})

// Chart palette & tooltip follow the active site theme (light / dark + Appearance)
const chartTheme = useChartTheme()

// Line chart options (for user trend chart)
const lineOptions = computed(() => ({
  animation: false as const,
  transitions: {
    active: {
      animation: {
        duration: 0
      }
    }
  },
  responsive: true,
  maintainAspectRatio: false,
  interaction: {
    intersect: false,
    mode: 'index' as const
  },
  plugins: {
    legend: {
      position: 'top' as const,
      labels: {
        color: chartTheme.value.text,
        usePointStyle: true,
        pointStyle: 'circle',
        boxWidth: 8,
        boxHeight: 8,
        padding: 15,
        font: {
          size: 11
        }
      }
    },
    tooltip: {
      ...chartTooltipStyle(chartTheme.value),
      itemSort: (a: any, b: any) => {
        const aValue = typeof a?.raw === 'number' ? a.raw : Number(a?.parsed?.y ?? 0)
        const bValue = typeof b?.raw === 'number' ? b.raw : Number(b?.parsed?.y ?? 0)
        return bValue - aValue
      },
      callbacks: {
        label: (context: any) => {
          return `${context.dataset.label}: ${formatTokens(context.raw)}`
        }
      }
    }
  },
  scales: {
    x: {
      border: { display: false },
      grid: {
        color: chartTheme.value.grid
      },
      ticks: {
        color: chartTheme.value.text,
        font: {
          size: 10
        }
      }
    },
    y: {
      border: { display: false },
      grid: {
        color: chartTheme.value.grid
      },
      ticks: {
        color: chartTheme.value.text,
        font: {
          size: 10
        },
        callback: (value: string | number) => formatTokens(Number(value))
      }
    }
  }
}))

// User trend chart data
const userTrendChartData = computed(() => {
  if (!userTrend.value?.length) return null

  const getDisplayName = (point: UserUsageTrendPoint): string => {
    const username = point.username?.trim()
    if (username) {
      return username
    }

    const email = point.email?.trim()
    if (email) {
      return email
    }

    return t('admin.redeem.userPrefix', { id: point.user_id })
  }

  // Group by user_id to avoid merging different users with the same display name
  const userGroups = new Map<number, { name: string; data: Map<string, number> }>()
  const allDates = new Set<string>()

  userTrend.value.forEach((point) => {
    allDates.add(point.date)
    const key = point.user_id
    if (!userGroups.has(key)) {
      userGroups.set(key, { name: getDisplayName(point), data: new Map() })
    }
    userGroups.get(key)!.data.set(point.date, point.tokens)
  })

  const sortedDates = Array.from(allDates).sort()
  const colors = chartTheme.value.categorical

  const datasets = Array.from(userGroups.values()).map((group, idx) => ({
    label: group.name,
    data: sortedDates.map((date) => group.data.get(date) || 0),
    borderColor: colors[idx % colors.length],
    backgroundColor: `${colors[idx % colors.length]}20`,
    fill: false,
    tension: 0.3
  }))

  return {
    labels: sortedDates,
    datasets
  }
})

// Format helpers
const formatTokens = (value: number | undefined): string => {
  if (value === undefined || value === null) return '0'
  if (value >= 1_000_000_000) {
    return `${(value / 1_000_000_000).toFixed(2)}B`
  } else if (value >= 1_000_000) {
    return `${(value / 1_000_000).toFixed(2)}M`
  } else if (value >= 1_000) {
    return `${(value / 1_000).toFixed(2)}K`
  }
  return value.toLocaleString()
}

const toFiniteNumber = (value: unknown): number => {
  const numberValue = Number(value)
  return Number.isFinite(numberValue) ? numberValue : 0
}

const formatNumber = (value: number | null | undefined): string => {
  return toFiniteNumber(value).toLocaleString()
}

const formatCost = (value: number | null | undefined): string => {
  const safeValue = toFiniteNumber(value)
  if (safeValue >= 1000) {
    return (safeValue / 1000).toFixed(2) + 'K'
  } else if (safeValue >= 1) {
    return safeValue.toFixed(2)
  } else if (safeValue >= 0.01) {
    return safeValue.toFixed(3)
  }
  return safeValue.toFixed(4)
}

const formatDuration = (value: number | null | undefined): string => {
  const safeMs = toFiniteNumber(value)
  if (safeMs <= 0) return ''
  if (safeMs >= 1000) return `${(safeMs / 1000).toFixed(2)}s`
  return `${Math.round(safeMs)}ms`
}

const formatUpstreamCurrency = (unit: string, value: number): string => {
  const safe = toFiniteNumber(value)
  const formatted = Math.abs(safe) >= 1000
    ? safe.toLocaleString(undefined, { minimumFractionDigits: 2, maximumFractionDigits: 2 })
    : safe.toFixed(2)
  const upper = (unit || 'USD').trim().toUpperCase()
  if (upper === 'USD') return `$${formatted}`
  if (upper === 'CNY' || upper === 'RMB') return `¥${formatted}`
  if (upper === 'EUR') return `€${formatted}`
  return `${formatted} ${upper}`
}

const goToUserUsage = (item: UserSpendingRankingItem) => {
  void router.push({
    path: '/admin/usage',
    query: {
      user_id: String(item.user_id),
      start_date: startDate.value,
      end_date: endDate.value
    }
  })
}

const goToAccountsStatus = (status: string) => {
  void router.push({
    path: '/admin/accounts',
    query: { status }
  })
}

// Date range change handler
const onDateRangeChange = (range: {
  startDate: string
  endDate: string
  preset: string | null
}) => {
  if (range.startDate) startDate.value = range.startDate
  if (range.endDate) endDate.value = range.endDate
  selectedPreset.value = range.preset
  rangeSelected.value = true

  // Auto-select granularity based on date range
  const start = new Date(startDate.value)
  const end = new Date(endDate.value)
  const daysDiff = Math.ceil((end.getTime() - start.getTime()) / (1000 * 60 * 60 * 24))

  // If range is 1 day, use hourly granularity
  if (Number.isFinite(daysDiff) && daysDiff <= 1) {
    granularity.value = 'hour'
  } else {
    granularity.value = 'day'
  }

  loadChartData()
  reloadRankingForScope()
}

const onGranularityChange = () => {
  void loadTokenTrend()
  void loadUsersTrend()
}

const resetToDefaultRange = () => {
  const resetRange = toolbarRef.value?.resetToPreset?.('last24Hours') ?? null
  const range = resetRange
    ? { start: resetRange.startDate, end: resetRange.endDate }
    : lastDayRange()
  startDate.value = range.start
  endDate.value = range.end
  granularity.value = 'hour'
  selectedPreset.value = 'last24Hours'
  rangeSelected.value = false
  loadChartData()
  reloadRankingForScope()
}

// Load data
const loadDashboardOverview = async (forceRefresh = false) => {
  overviewRequest?.abort()
  const controller = new AbortController()
  overviewRequest = controller
  const { signal } = controller
  const cacheGen = getViewCacheGeneration()
  const current = () => !signal.aborted && isViewCacheGenerationCurrent(cacheGen)
  loading.value = true
  try {
    const response = await adminAPI.dashboard.getSnapshotV2({
      signal,
      include_stats: true,
      include_trend: false,
      include_model_stats: false,
      include_group_stats: false,
      include_users_trend: false,
      ...(forceRefresh ? { refresh: true } : {})
    })
    if (!current()) return
    if (!response.stats) throw new Error('Missing dashboard overview')
    stats.value = response.stats
    dashboardError.value = false
    persistDashboardOverview(cacheGen)
  } catch (error) {
    if (!current() || isReportCanceled(error)) return
    dashboardError.value = true
    console.error('Error loading dashboard overview:', error)
  } finally {
    if (overviewRequest === controller) {
      overviewRequest = undefined
      loading.value = false
    }
  }
}

const loadChartData = (forceRefresh = false) => {
  void loadTokenTrend(forceRefresh)
  void loadModels(forceRefresh)
  void loadUsersTrend(forceRefresh)
}

const loadUpstreamOverview = async (manual = false) => {
  if (authStore.isAdminObserver) return
  if (typeof getUpstreamMonitorOverview !== 'function') return
  const currentSeq = ++upstreamOverviewSeq
  const cacheGen = getViewCacheGeneration()
  upstreamRefreshing.value = manual
  try {
    const res = await getUpstreamMonitorOverview()
    if (currentSeq !== upstreamOverviewSeq || !isViewCacheGenerationCurrent(cacheGen)) return
    upstreamOverview.value = res
    persistDashboardOverview(cacheGen)
  } catch {
    // Non-blocking supplementary card: never fail the primary dashboard on monitor errors.
  } finally {
    if (currentSeq === upstreamOverviewSeq) upstreamRefreshing.value = false
  }
}

const onRefresh = () => {
  void loadDashboardOverview(true)
  loadChartData(true)
  reloadRankingForScope(true)
  void loadUpstreamOverview(true)
}

onUnmounted(() => {
  overviewRequest?.abort()
  upstreamOverviewSeq++
})

onMounted(() => {
  void refreshBatchImageAccess()
  void loadDashboardOverview()
  loadChartData()
  void loadUpstreamOverview()
})
</script>

<style scoped>
.admin-trend-card :deep(.h-48) {
  height: 280px;
}

.admin-model-card :deep(.max-h-56) {
  max-height: 300px;
}
</style>
