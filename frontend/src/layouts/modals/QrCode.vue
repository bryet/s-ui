<template>
  <v-dialog
    transition="dialog-bottom-transition"
    width="400"
  >
    <v-card
      id="qrcode-modal"
      class="rounded-lg"
      :loading="loading"
    >
      <v-card-title>
        <v-row>
          <v-col>QrCode</v-col>
          <v-spacer />
          <v-col cols="auto">
            <v-icon
              :aria-label="$t('actions.close')"
              icon="mdi-close-box"
              @click="closeModal"
            />
          </v-col>
        </v-row>
      </v-card-title>
      <v-divider />
      <v-skeleton-loader
        v-if="loading"
        class="mx-auto border"
        width="80%"
        type="text, image, divider, text, image"
      />
      <v-card-text
        style="overflow-y: auto; padding: 0"
        :hidden="loading"
      >
        <v-tabs
          v-model="tab"
          density="compact"
          fixed-tabs
          align-tabs="center"
        >
          <v-tab value="sub">
            {{ $t('setting.sub') }}
          </v-tab>
          <v-tab value="link">
            {{ $t('client.links') }}
          </v-tab>
        </v-tabs>
        <v-window
          v-model="tab"
          style="margin-top: 10px;"
        >
          <v-window-item value="sub">
            <v-row>
              <v-col style="text-align: center;">
                <v-chip>{{ $t('setting.sub') }}</v-chip><br>
                <QrcodeVue
                  :value="clientSub"
                  :size="size"
                  :margin="1"
                  style="border-radius: 1rem; cursor: copy;"
                  @click="copyToClipboard(clientSub)"
                />
              </v-col>
            </v-row>
            <v-row>
              <v-col style="text-align: center;">
                <v-chip>{{ $t('setting.jsonSub') }}</v-chip><br>
                <QrcodeVue
                  :value="clientSub + '?format=json'"
                  :size="size"
                  :margin="1"
                  style="border-radius: 1rem; cursor: copy;"
                  @click="copyToClipboard(clientSub + '?format=json')"
                />
              </v-col>
            </v-row>
            <v-row>
              <v-col style="text-align: center;">
                <v-chip>{{ $t('setting.clashSub') }}</v-chip><br>
                <QrcodeVue
                  :value="clientSub + '?format=clash'"
                  :size="size"
                  :margin="1"
                  style="border-radius: 1rem; cursor: copy;"
                  @click="copyToClipboard(clientSub + '?format=clash')"
                />
              </v-col>
            </v-row>
            <v-row>
              <v-col style="text-align: center;">
                <v-chip>SING-BOX (scan only)</v-chip><br>
                <QrcodeVue
                  :value="singbox"
                  :size="size"
                  :margin="1"
                  style="border-radius: .8rem; cursor: not-allowed;"
                />
              </v-col>
            </v-row>
            <v-row>
              <v-col style="text-align: center;">
                <v-chip>HAPP (scan only)</v-chip><br>
                <QrcodeVue
                  :value="happ"
                  :size="size"
                  :margin="1"
                  style="border-radius: .8rem; cursor: not-allowed;"
                />
              </v-col>
            </v-row>
            <v-row>
              <v-col style="text-align: center;">
                <v-chip>GHOSTLANE (scan only)</v-chip><br>
                <QrcodeVue
                  :value="ghostlane"
                  :size="size"
                  :margin="1"
                  style="border-radius: .8rem; cursor: not-allowed;"
                />
              </v-col>
            </v-row>
          </v-window-item>
          <v-window-item value="link">
            <v-row
              v-for="(l, index) in clientLinks"
              :key="index"
            >
              <v-col style="text-align: center;">
                <v-chip>{{ l.remark?? $t('client.' + l.type) }}</v-chip><br>
                <QrcodeVue
                  :value="l.uri"
                  :size="size"
                  :margin="1"
                  style="border-radius: .5rem; cursor: copy;"
                  role="button"
                  tabindex="0"
                  :aria-label="$t('copyToClipboard') + ': ' + (l.remark ?? l.type)"
                  @click="copyToClipboard(l.uri)"
                  @keydown.enter.prevent="copyToClipboard(l.uri)"
                  @keydown.space.prevent="copyToClipboard(l.uri)"
                />
              </v-col>
            </v-row>
          </v-window-item>
        </v-window>
      </v-card-text>
    </v-card>
  </v-dialog>
</template>

<script lang="ts">
import QrcodeVue from 'qrcode.vue'
import Data from '@/store/modules/data'
import Clipboard from 'clipboard'
import { i18n } from '@/locales'
import { push } from 'notivue'
import { Client } from '@/types/clients'
import type { Inbound } from '@/types/inbounds'
import { l2tpConnectionLinks } from '@/plugins/l2tpConnection'

export default {
  components: { QrcodeVue },
  props: {
    id: { type: Number, required: true },
    visible: { type: Boolean, required: true },
  },
  emits: ['close'],
  data() {
    return {
      tab: "sub",
      client: <Client>{},
      loading: false,
      loadGeneration: 0,
      boundInbounds: [] as Inbound[],
    }
  },
  computed: {
    clientSub() {
      return Data().subURI + this.client.name
    },
    singbox() {
      const url = Data().subURI + this.client.name + "?format=json"
      return "sing-box://import-remote-profile?url=" +  encodeURIComponent(url) + "#" + this.client.name
    },
    // Happ takes the subscription URL as it is, unencoded, after happ://add/.
    happ() {
      return "happ://add/" + this.clientSub + "?format=happ"
    },
    // Ghostlane takes the subscription URL the same way and reads the plain links.
    ghostlane() {
      return "ghostlane://add/" + this.clientSub
    },
    clientLinks() {
      return [...(this.client.links ?? []).filter(link => !/^l2tp:\/\//i.test(link.uri.trim())), ...l2tpConnectionLinks(this.client, this.boundInbounds)]
    },
    size() {
      if (window.innerWidth > 380) return 300
      if (window.innerWidth > 330) return 280
      return 250
    }
  },
  watch: {
    visible(value) {
      if (value) {
        this.tab = "sub"
        this.load()
      } else this.clearData()
    },
    id() {
      if (this.$props.visible) this.load()
    },
  },
  beforeUnmount() {
    this.clearData()
  },
  methods: {
    clearData() {
      this.loadGeneration++
      this.client = {} as Client
      this.boundInbounds = []
      this.loading = false
    },
    closeModal() {
      this.clearData()
      this.$emit('close')
    },
    async load() {
      this.clearData()
      const generation = this.loadGeneration
      const id = this.$props.id
      this.loading = true
      try {
        if (id <= 0) return
        const client = await Data().loadClients(id)
        if (generation !== this.loadGeneration || !this.$props.visible || id !== this.$props.id) return
        // An empty list asks the API for ALL inbounds, including unrelated PSKs.
        const bound = client.inbounds ?? []
        const inbounds = bound.length ? await Data().loadInbounds(bound) : []
        if (generation !== this.loadGeneration || !this.$props.visible || id !== this.$props.id) return
        this.client = client
        this.boundInbounds = inbounds
      } finally {
        if (generation === this.loadGeneration) this.loading = false
      }
    },
    copyToClipboard(txt:string) {
      const hiddenButton = document.createElement('button')
      hiddenButton.className = 'clipboard-btn'
      document.body.appendChild(hiddenButton)

      const clipboard = new Clipboard('.clipboard-btn', {
        text: () => txt,
        container: document.getElementById('qrcode-modal')?? undefined
      });

      clipboard.on('success', () => {
        clipboard.destroy()
        push.success({
          message: i18n.global.t('success') + ": " + i18n.global.t('copyToClipboard'),
          duration: 5000,
        })
      })

      clipboard.on('error', () => {
        clipboard.destroy()
        push.error({
          message: i18n.global.t('failed') + ": " + i18n.global.t('copyToClipboard'),
          duration: 5000,
        })
      })

      // Perform click on hidden button to trigger copy
      hiddenButton.click()
      document.body.removeChild(hiddenButton)
    }
  }
}
</script>