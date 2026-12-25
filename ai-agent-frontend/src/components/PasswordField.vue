<template>
  <div class="password-field">
    <label :for="id">{{ label }}</label>
    <div class="control">
      <input :id="id" required :name="name" :type="visible ? 'text' : 'password'"
             :autocomplete="autocomplete" :placeholder="placeholder" />
      <button type="button" :aria-label="(visible ? '隐藏' : '显示') + label"
              @mousedown.prevent @click="visible = !visible">
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" aria-hidden="true">
          <path d="M2 12Q12 -3 22 12Q12 27 2 12Z" />
          <circle cx="12" cy="12" r="3" />
          <path v-if="visible" d="M3 3 21 21" />
        </svg>
      </button>
    </div>
  </div>
</template>

<script setup>
import { ref, useId } from 'vue'
defineProps({ name: String, label: String, autocomplete: String, placeholder: String })
const id = useId()
const visible = ref(false)
</script>

<style scoped>
.password-field { display: grid; gap: 6px; font-size: 12px; color: var(--ink-soft); }
.control { position: relative; }
input { width: 100%; padding: 12px 46px 12px 14px; border: 1px solid var(--line); background: var(--ui-surface); border-radius: 10px; font-size: 14px; color: var(--ink); }
input:focus { outline: none; border-color: var(--ui-accent); box-shadow: 0 0 0 3px var(--ui-tint); }
input::-ms-reveal { display: none; }
button { position: absolute; inset: 0 0 0 auto; width: 44px; color: inherit; display: grid; place-items: center; }
button:hover { color: var(--ink); }
svg { width: 19px; }
</style>
