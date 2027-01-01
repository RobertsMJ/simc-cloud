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

  <div v-if="parsedInput">
    <!-- {{ parsedInput }} -->
    <template v-for="(item, idx) in parsedInput.equipped.items" :key="idx">
      <!-- TODO: wowhead tooltip -->
      <a
        :href="`https://www.wowhead.com/item=${item.id}`"
        :data-wowhead="`bonus=${item.bonus_id?.join(':')}`"
        data-game="wow"
        data-type="item"
        >{{ item.id }}</a
      >
    </template>
  </div>
  <pre v-if="parseError">
    {{ parseError }}
  </pre>
</template>
<style scoped></style>
