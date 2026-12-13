<template>
  <v-card>
    <v-card-subtitle>L2TP/IPsec</v-card-subtitle>
    <v-card-text>{{ $t('types.l2tp.description') }}</v-card-text>
    <v-row>
      <v-col cols="12" sm="6" md="4">
        <v-text-field v-model="data.listen" :label="$t('types.l2tp.listen')" hide-details />
      </v-col>
      <v-col cols="12" sm="6" md="4">
        <v-text-field v-model.number="data.listen_port" type="number" min="1" max="65535" :label="$t('types.l2tp.ikePort')" hide-details />
      </v-col>
      <v-col cols="12" sm="6" md="4">
        <v-text-field v-model="data.public_ip" :label="$t('types.l2tp.publicIP')" hide-details />
      </v-col>
    </v-row>
    <v-row>
      <v-col cols="12" sm="6" md="4">
        <v-text-field v-model="data.psk" type="password" :label="$t('types.l2tp.psk')" hide-details autocomplete="new-password">
          <template #append-inner>
            <v-btn v-tooltip:top="$t('types.l2tp.resetPSK')" :aria-label="$t('types.l2tp.resetPSK')" icon="mdi-refresh" variant="text" size="x-small" @click="resetPSK" />
          </template>
        </v-text-field>
      </v-col>
      <v-col cols="12" sm="6" md="4">
        <v-text-field v-model="data.pool" :label="$t('types.l2tp.pool')" hide-details />
      </v-col>
    </v-row>
  </v-card>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import type { Inbound, L2TP } from '@/types/inbounds'
import RandomUtil from '@/plugins/randomUtil'

const model = defineModel<Inbound>('data', { required: true })
const data = computed(() => model.value as L2TP)
function resetPSK() {
  data.value.psk = RandomUtil.randomSeq(32)
}
</script>
