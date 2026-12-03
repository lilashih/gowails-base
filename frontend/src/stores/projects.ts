import { computed, ref } from "vue";
import { defineStore } from "pinia";
import { useLoadingStore } from "@/stores/loading";
import { useLogsStore } from "@/stores/logs";
import {
  CheckProjectStatus,
  InstallProject,
  ListProjects,
  OpenProject,
  StartProject,
  StopProject,
} from "@bindings/gbase/src/service/panel/service.js";

export interface ProjectConfig {
  os: string;
  title: string;
  key: string;
  type: string;
  start: string;
  stop: string;
  install: string;
}

export interface ProjectItem {
  Config: ProjectConfig;
  path: string;
  running: boolean;
}

function toErrorMessage(err: unknown) {
  return err instanceof Error ? err.message : String(err);
}

function isProjectConfig(value: unknown): value is ProjectConfig {
  if (!value || typeof value !== "object") {
    return false;
  }

  const config = value as Partial<ProjectConfig>;
  return [
    config.os,
    config.title,
    config.key,
    config.type,
    config.start,
    config.stop,
    config.install,
  ].every((item) => typeof item === "string");
}

function isProjectItem(value: unknown): value is ProjectItem {
  if (!value || typeof value !== "object") {
    return false;
  }

  const project = value as Partial<ProjectItem>;
  return isProjectConfig(project.Config) && typeof project.path === "string" && typeof project.running === "boolean";
}

function normalizeProjects(value: unknown): ProjectItem[] {
  if (!Array.isArray(value)) {
    return [];
  }

  return value.filter(isProjectItem);
}

export const useProjectsStore = defineStore("projects", () => {
  const projects = ref<ProjectItem[]>([]);
  const loaded = ref(false);
  const error = ref("");
  const busyKey = ref<string | null>(null);

  const runningCount = computed(() => projects.value.filter((project) => project.running).length);

  async function refreshProjects() {
    const result = await ListProjects();
    projects.value = normalizeProjects(result);
    loaded.value = true;
  }

  function updateProjectRunning(key: string, running: boolean) {
    const target = projects.value.find((project) => project.Config.key === key);
    if (target) {
      target.running = running;
    }
  }

  async function refreshProjectStatus(key: string) {
    const running = await CheckProjectStatus(key);
    updateProjectRunning(key, running);
    return running;
  }

  async function loadProjects() {
    const loading = useLoadingStore();
    error.value = "";
    try {
      await loading.withLoading("讀取中", refreshProjects);
    } catch (err) {
      error.value = toErrorMessage(err);
      loaded.value = true;
    }
  }

  async function runProjectAction(key: string, label: string, task: () => Promise<unknown>) {
    const loading = useLoadingStore();
    const logs = useLogsStore();
    busyKey.value = key;
    error.value = "";
    try {
      await loading.withLoading(`${label}中`, async () => {
        await task();
      });
    } catch (err) {
      const message = toErrorMessage(err);
      error.value = message;
      logs.addLog({
        level: "error",
        message: `${label}失敗：${message}`,
        timestamp: "",
      });
    } finally {
      busyKey.value = null;
    }
  }

  function openProject(key: string) {
    return runProjectAction(key, "開啟資料夾", () => OpenProject(key));
  }

  function startProject(key: string) {
    return runProjectAction(key, "啟動", async () => {
      let startError: unknown = null;
      try {
        const running = await StartProject(key);
        updateProjectRunning(key, running);
      } catch (err) {
        startError = err;
      }

      const latestRunning = await refreshProjectStatus(key).catch(() => {
        if (startError) {
          updateProjectRunning(key, false);
        }
        return projects.value.find((project) => project.Config.key === key)?.running ?? false;
      });

      if (!latestRunning) {
        throw startError ?? new Error("啟動後狀態檢查未通過，服務未在執行中");
      }
    });
  }

  function stopProject(key: string) {
    return runProjectAction(key, "停止", async () => {
      let stopError: unknown = null;
      try {
        const running = await StopProject(key);
        updateProjectRunning(key, running);
      } catch (err) {
        stopError = err;
      }

      const latestRunning = await refreshProjectStatus(key).catch(() => {
        return projects.value.find((project) => project.Config.key === key)?.running ?? false;
      });

      if (latestRunning) {
        throw stopError ?? new Error("停止後狀態檢查未通過，服務仍在執行中");
      }
    });
  }

  function installProject(key: string) {
    return runProjectAction(key, "重新安裝", () => InstallProject(key));
  }

  return {
    projects,
    loaded,
    error,
    busyKey,
    runningCount,
    loadProjects,
    refreshProjectStatus,
    openProject,
    startProject,
    stopProject,
    installProject,
  };
});
