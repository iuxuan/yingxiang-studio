<script setup lang="ts">
import { computed, type Component } from 'vue';
import {
  ArrowDown,
  ArrowRight,
  ArrowUp,
  BookOpen,
  Check,
  ChevronDown,
  ChevronRight,
  CircleHelp,
  Eye,
  FileText,
  Folder,
  History,
  Home,
  Image,
  Layers,
  LayoutGrid,
  ListFilter,
  Maximize2,
  Plus,
  Save,
  Search,
  Settings,
  Sparkles,
  Upload,
  User,
  Users,
  X,
} from '@lucide/vue';

const props = withDefaults(defineProps<{ name: string; size?: number }>(), { size: 18 });

const icons: Record<string, Component> = {
  home: Home,
  folder: Folder,
  user: User,
  people: Users,
  search: Search,
  book: BookOpen,
  panels: LayoutGrid,
  layers: Layers,
  scene: Image,
  history: History,
  save: Save,
  upload: Upload,
  help: CircleHelp,
  settings: Settings,
  chevron: ChevronRight,
  down: ChevronDown,
  plus: Plus,
  filter: ListFilter,
  check: Check,
  close: X,
  note: FileText,
  arrow: ArrowRight,
  up: ArrowUp,
  arrowDown: ArrowDown,
  sparkles: Sparkles,
  expand: Maximize2,
  eye: Eye,
};

const iconComponent = computed(() => icons[props.name] ?? FileText);
</script>

<template>
  <component
    :is="iconComponent"
    :size="size"
    :stroke-width="1.75"
    aria-hidden="true"
    class="wb-icon"
  />
</template>
