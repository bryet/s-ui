<template>
  <v-card subtitle="L2TP/IPsec">
    <v-alert
      type="info"
      variant="tonal"
      class="my-3"
    >
      {{ $t('types.l2tp.info') }}
    </v-alert>
    <v-row>
      <v-col
        cols="12"
        sm="6"
        md="4"
      >
        <v-text-field
          v-model="data.listen"
          :label="$t('types.l2tp.listen')"
          hide-details
        />
      </v-col>
      <v-col
        cols="12"
        sm="6"
        md="4"
      >
        <v-text-field
          v-model.number="data.listen_port"
          :label="$t('types.l2tp.port')"
          type="number"
          min="1"
          max="65535"
          hide-details
        />
      </v-col>
      <v-col
        cols="12"
        sm="6"
        md="4"
      >
        <v-text-field
          v-model="data.public_ip"
          :label="$t('types.l2tp.publicIP')"
          hide-details
        />
      </v-col>
      <v-col
        cols="12"
        sm="6"
        md="4"
      >
        <v-text-field
          v-model="data.psk"
          :label="$t('types.l2tp.psk')"
          type="password"
          hide-details
        >
          <template #append-inner>
            <v-btn
              v-tooltip="$t('reset')"
              :aria-label="$t('reset') + ' PSK'"
              icon="mdi-refresh"
              variant="text"
              size="x-small"
              @click="data.psk = RandomUtil.randomSeq(32)"
            />
          </template>
        </v-text-field>
      </v-col>
      <v-col
        cols="12"
        sm="6"
        md="4"
      >
        <v-text-field
          v-model="data.pool"
          :label="$t('types.l2tp.pool')"
          hide-details
        />
      </v-col>
    </v-row>
  </v-card>
</template>

<script setup lang="ts">
import type { L2TP } from '@/types/inbounds'
import RandomUtil from '@/plugins/randomUtil'

const data = defineModel<L2TP>('data', { required: true })
</script>
