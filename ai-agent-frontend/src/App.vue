<template>
  <router-view v-slot="{ Component }">
    <transition name="page" mode="out-in">
      <component :is="Component" />
    </transition>
  </router-view>
</template>

<script setup></script>

<style>
@media (prefers-reduced-motion: no-preference) {
  .page-enter-active { transition: opacity .16s ease; }
  .page-leave-active { transition: opacity .1s ease; }
}
.page-enter-from,
.page-leave-to {
  opacity: 0;
}
</style>
