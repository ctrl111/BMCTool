import { ref } from "vue";

/** App.vue watches this to open a tab/page from child views. */
export const pendingPage = ref<string | null>(null);

export function goToPage(key: string) {
  pendingPage.value = key;
}
