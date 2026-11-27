<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import { useRoute } from "vue-router";
import { Candy, PanelLeftClose, PanelLeftOpen, PanelRightClose, PanelRightOpen } from "lucide-vue-next";
import { useAppInfoStore } from "@/stores/app_info";
import SidebarNav from "@/components/layout/SidebarNav.vue";
import LiveLogPanel from "@/components/log/LiveLogPanel.vue";
import IconButton from "@/components/ui/IconButton.vue";

const route = useRoute();
const appInfoStore = useAppInfoStore();
const sidebarCollapsed = ref(false);
const logPanelOpen = ref(true);
const appTitle = computed(() => appInfoStore.info.name);
const appVersion = computed(() => appInfoStore.info.version);
const appMode = computed(() => appInfoStore.info.mode === "release" ? "" : appInfoStore.info.mode);

onMounted(() => {
  appInfoStore.loadAppInfo().catch(console.error);
});
</script>

<template>
  <div class="grid h-screen grid-cols-[auto_minmax(0,1fr)_auto] overflow-hidden bg-app-bg text-app-text">
    <aside
      class="flex min-h-0 flex-col border-r border-app-border bg-app-surface transition-[width] duration-200"
      :class="sidebarCollapsed ? 'w-[70px]' : 'w-[236px]'"
    >
      <div class="flex h-14 flex-none items-center gap-3 border-b border-app-border px-3">
        <div class="grid h-10 w-11 shrink-0 place-items-center rounded-lg bg-app-inverse text-app-text-inverse">
          <Candy class="h-4 w-4" />
        </div>
        <Transition
          enter-active-class="transition-opacity duration-200 ease-out"
          enter-from-class="opacity-0"
          enter-to-class="opacity-100"
          leave-active-class="transition-opacity duration-150 ease-in"
          leave-from-class="opacity-100"
          leave-to-class="opacity-0"
        >
          <p v-if="!sidebarCollapsed" class="min-w-0 truncate text-sm font-semibold text-app-text whitespace-nowrap">{{ appTitle }}</p>
        </Transition>
      </div>
      <SidebarNav class="min-h-0 flex-1" :collapsed="sidebarCollapsed" />
      <div class="mt-auto grid flex-none gap-3 px-3 pb-4">
        <Transition
          enter-active-class="transition-opacity duration-200 ease-out"
          enter-from-class="opacity-0"
          enter-to-class="opacity-100"
          leave-active-class="transition-opacity duration-150 ease-in"
          leave-from-class="opacity-100"
          leave-to-class="opacity-0"
        >
          <div
            v-if="!sidebarCollapsed"
            class="rounded-lg border border-app-border bg-app-surface-muted px-3 py-2.5 text-xs text-app-text-muted whitespace-nowrap overflow-hidden"
          >
            v{{ appVersion }}<span v-if="appMode"> · {{ appMode }}</span>
          </div>
        </Transition>
        <button
          type="button"
          class="flex h-9 w-full items-center gap-3 rounded-md px-3.5 py-2 text-xs text-app-text-muted transition cursor-pointer hover:bg-app-bg hover:text-app-text overflow-hidden"
          :aria-label="sidebarCollapsed ? '展開選單' : '收合選單'"
          :title="sidebarCollapsed ? '展開選單' : '收合選單'"
          @click="sidebarCollapsed = !sidebarCollapsed"
        >
          <PanelLeftOpen v-if="sidebarCollapsed" class="h-4 w-4 shrink-0" />
          <PanelLeftClose v-else class="h-4 w-4 shrink-0" />
          <Transition
            enter-active-class="transition-opacity duration-200 ease-out"
            enter-from-class="opacity-0"
            enter-to-class="opacity-100"
            leave-active-class="transition-opacity duration-150 ease-in"
            leave-from-class="opacity-100"
            leave-to-class="opacity-0"
          >
            <span v-if="!sidebarCollapsed" class="truncate whitespace-nowrap">收合選單</span>
          </Transition>
        </button>
      </div>
    </aside>

    <section class="flex min-w-0 min-h-0 flex-col overflow-hidden">
      <div class="flex h-14 flex-none items-center justify-between border-b border-app-border bg-app-surface px-4">
        <div class="min-w-0">
          <p class="truncate text-lg font-semibold text-app-text">{{ route.meta.title || ' ' }}</p>
        </div>
        <IconButton class="cursor-pointer" :label="logPanelOpen ? '收合右側 log' : '展開右側 log'" @click="logPanelOpen = !logPanelOpen">
          <PanelRightClose v-if="logPanelOpen" class="h-4 w-4" />
          <PanelRightOpen v-else class="h-4 w-4" />
        </IconButton>
      </div>

      <main class="min-h-0 flex-1 overflow-hidden">
        <RouterView v-slot="{ Component }">
          <component :is="Component" class="h-full min-h-0" />
        </RouterView>
      </main>
    </section>

    <section
      class="flex min-h-0 flex-col overflow-hidden border-l border-app-border bg-app-log-bg transition-[width,min-width] duration-200"
      :class="logPanelOpen ? 'w-96 min-w-96' : 'w-0 min-w-0 border-l-0'"
    >
      <LiveLogPanel class="h-full" />
    </section>
  </div>
</template>
