<template>
  <section class="surface-card" aria-labelledby="detail-secrets-title">
    <div class="card-header">
      <span id="detail-secrets-title" class="card-title">Secrets</span>
      <span class="count-pill">{{ secrets?.length || 0 }}</span>
    </div>

    <div v-if="!secrets?.length" class="card-body text-center text-3">
      No secrets attached
    </div>

    <template v-else>
      <!-- Desktop Table -->
      <div tabindex="0" role="region" aria-labelledby="detail-secrets-title" class="table-wrapper desktop-table-view">
        <table class="data-table">
          <thead>
            <tr>
              <th>Name</th>
              <th>Target</th>
              <th class="text-end" style="width: 140px;">Secret ID</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="(secret, idx) in secrets" :key="`${secret.id}-${secret.target}-${idx}`">
              <th class="fw-500 text-1">{{ secret.name }}</th>
              <td class="mono text-2">{{ secret.target }}</td>
              <td class="text-end mono text-3" :title="secret.id">
                {{ secret.id ? secret.id.substring(0, 12) : '—' }}
              </td>
            </tr>
          </tbody>
        </table>
      </div>

      <!-- Mobile 2-Row Cards -->
      <div class="card-body mobile-cards-view">
        <div
          v-for="(secret, idx) in secrets"
          :key="`mob-${secret.id}-${secret.target}-${idx}`"
          class="mobile-item-card"
          style="cursor: default;"
        >
          <div class="mobile-card-top">
            <span class="fw-500 text-1 text-truncate">{{ secret.name }}</span>
            <span class="mono text-3">{{ secret.id ? secret.id.substring(0, 12) : '—' }}</span>
          </div>
          <div class="mobile-card-bottom">
            <span class="mono text-2 text-truncate">{{ secret.target }}</span>
          </div>
        </div>
      </div>
    </template>
  </section>
</template>

<script setup lang="ts">
export interface SecretRef {
  id: string;
  name: string;
  target: string;
}

defineProps<{
  secrets?: SecretRef[];
}>();
</script>
