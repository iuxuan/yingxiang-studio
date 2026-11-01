<script setup lang="ts">
import { shotOptions, type Panel } from '../draft.ts';
defineProps<{ panel: Panel; number: number; compact?: boolean }>();
</script>

<template>
  <div class="panel-frame" :class="{ compact }">
    <div class="frame-top"><span>{{ String(number).padStart(2, '0') }}</span><span>{{ shotOptions.find(s => s.id === panel.shot)?.name }}</span></div>
    <svg viewBox="0 0 300 170" role="img" aria-label="构图占位示意，尚未绘制" class="frame-sketch">
      <path d="M22 38V18H42 M258 18H278V38 M278 132V152H258 M42 152H22V132" fill="none" stroke="currentColor" opacity=".35" />
      <path d="M35 135H265 M65 134V100H240V134 M79 99V83H230V99" fill="none" stroke="currentColor" stroke-width="2" opacity=".35" />
      <g v-if="panel.shot !== 'EXTREME_CLOSE_UP'" :transform="panel.shot === 'CLOSE_UP' ? 'translate(-75,-16) scale(1.5)' : ''" fill="var(--sketch-fill)" stroke="currentColor" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round">
        <path d="M105 130L109 99Q110 86 126 86Q144 86 146 101L150 130Z" />
        <ellipse cx="127" cy="65" rx="19" ry="22" /><path d="M108 60Q107 38 127 40Q146 41 146 60L136 52L127 56L117 51Z" fill="currentColor" />
        <circle cx="119" cy="65" r="6" fill="none" /><circle cx="135" cy="65" r="6" fill="none" /><path d="M125 65H129 M124 77Q128 80 132 77" fill="none" />
        <path d="M188 126Q174 106 185 88L184 72L199 82L211 81L223 70L225 90Q238 111 224 128Z" /><path d="M199 100H200 M214 100H215 M204 108L210 108L207 112Z M209 120Q235 119 244 106" fill="none" />
      </g>
      <g v-else fill="var(--sketch-fill)" stroke="currentColor" stroke-width="2.5"><path d="M93 79L224 63L233 131L101 145Z" /><path d="M46 45Q104 39 131 76Q137 103 113 101L67 79Z" /><path d="M148 90L200 85 M150 101L209 96 M153 112L192 107" opacity=".4" /></g>
    </svg>
    <span class="frame-label">构图占位 · 尚未绘制</span>
  </div>
</template>
