<script setup lang="ts">
import { computed, type Component } from 'vue';
import {
  ArrowDown,
  ArrowLeft,
  ArrowRight,
  ArrowUp,
  ArrowUpRight,
  BookOpen,
  Check,
  ChevronDown,
  ChevronLeft,
  ChevronRight,
  CircleHelp,
  Compass,
  Download,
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
  Menu,
  Minimize2,
  Palette,
  PenTool,
  Plus,
  Save,
  Search,
  Settings,
  SlidersHorizontal,
  Sparkles,
  Upload,
  User,
  Users,
  Wand2,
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
  download: Download,
  help: CircleHelp,
  settings: Settings,
  sliders: SlidersHorizontal,
  chevron: ChevronRight,
  chevronLeft: ChevronLeft,
  down: ChevronDown,
  plus: Plus,
  filter: ListFilter,
  check: Check,
  close: X,
  note: FileText,
  arrow: ArrowRight,
  arrowLeft: ArrowLeft,
  arrowUpRight: ArrowUpRight,
  up: ArrowUp,
  arrowDown: ArrowDown,
  sparkles: Sparkles,
  wand: Wand2,
  pen: PenTool,
  palette: Palette,
  compass: Compass,
  menu: Menu,
  expand: Maximize2,
  minimize: Minimize2,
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
