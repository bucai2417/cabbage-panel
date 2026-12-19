<script setup>
import { computed, onMounted, onBeforeUnmount } from 'vue'
import Icon from './Icon.vue'
// 通用右键菜单：items = [{ label, icon, danger, disabled, action }]
const props = defineProps({ x: Number, y: Number, items: Array })
const emit = defineEmits(['close'])
function close(event) { if (!event.target.closest('.ctx-menu')) emit('close') }
function keydown(event) { if (event.key === 'Escape') emit('close') }
onMounted(() => { document.addEventListener('pointerdown', close); window.addEventListener('keydown', keydown) })
onBeforeUnmount(() => { document.removeEventListener('pointerdown', close); window.removeEventListener('keydown', keydown) })
const style = computed(() => ({ left: Math.max(8, Math.min(props.x, window.innerWidth - 210)) + 'px', top: Math.max(8, Math.min(props.y, window.innerHeight - props.items.length * 38 - 16)) + 'px' }))
function pick(item) { if (item.disabled) return; emit('close'); item.action?.() }
</script>
<template>
  <Teleport to="body"><div class="file-context-menu ctx-menu" role="menu"
    :style="style">
    <button v-for="item in items" :key="item.label" role="menuitem" :class="{ 'danger-text': item.danger }" :disabled="item.disabled" @click="pick(item)">
      <Icon v-if="item.icon" :name="item.icon" :size="15" />{{ item.label }}
    </button>
  </div></Teleport>
</template>
