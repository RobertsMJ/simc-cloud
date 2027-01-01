<script setup lang="ts">
import { ref } from 'vue'
import { type AddonExport } from './generated/models'
import { parseProfile } from './generated/api'

const addonInput = ref('')
const parsedInput = ref<AddonExport | null>(null)
const parseError = ref<string | null>(null)

async function onInputChanged() {
  parsedInput.value = null
  parseError.value = null

  try {
    const res = await parseProfile(new Blob([addonInput.value], { type: 'text/plain' }))
    if (res.status !== 200) {
      parseError.value = res.data.detail ?? 'Could not parse addon export'
      return
    }
    parsedInput.value = res.data.profile
  } catch (err) {
    console.error('failed to parse profile', err)
    parseError.value = 'Could not reach server'
  }
}
</script>
<template>
  <label for="addonInput">YEP</label>
  <textarea name="addonInput" v-model="addonInput" @change="onInputChanged" />

  <pre v-if="parsedInput">
    {{ parsedInput }}
  </pre>
  <pre v-if="parseError">
    {{ parseError }}
  </pre>
</template>
<style scoped></style>
