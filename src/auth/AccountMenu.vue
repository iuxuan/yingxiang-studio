<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from 'vue';
import { useAuth } from './context.ts';
import Icon from '../comic/components/WorkbenchIcon.vue';

const props = defineProps<{ hasUnsavedChanges: boolean }>();
const auth = useAuth();
const dialog = ref<HTMLDialogElement | null>(null);
const control = ref<HTMLElement | null>(null);
const mode = ref<'login' | 'register'>('login');
const username = ref(''), password = ref(''), confirmation = ref('');
const formError = ref(''), expanded = ref(false);

function open() {
  expanded.value = false;
  mode.value = 'login';
  password.value = '';
  confirmation.value = '';
  formError.value = '';
  username.value = auth.state.user?.username || username.value;
  dialog.value?.showModal();
}

function maySwitch() {
  return !props.hasUnsavedChanges || window.confirm('切换账号会关闭当前未保存的修改。已保存的草稿仍保留在原空间中。确认继续？');
}

async function submit() {
  formError.value = '';
  if (mode.value === 'register' && password.value !== confirmation.value) {
    formError.value = '两次输入的密码不一致。';
    return;
  }
  if (new TextEncoder().encode(password.value).length > 72 || [...password.value].length < 12) {
    formError.value = '密码至少 12 个字符，最多 72 字节。';
    return;
  }
  if (!maySwitch()) return;
  if (await auth.authenticate(mode.value, { username: username.value, password: password.value })) {
    password.value = '';
    confirmation.value = '';
    dialog.value?.close();
  }
}

async function logout() {
  if (!maySwitch()) return;
  if (await auth.authenticate('logout')) expanded.value = false;
}

function onPointerDown(event: PointerEvent) {
  if (expanded.value && control.value && event.target instanceof Node && !control.value.contains(event.target)) {
    expanded.value = false;
  }
}

onMounted(() => document.addEventListener('pointerdown', onPointerDown));
onBeforeUnmount(() => document.removeEventListener('pointerdown', onPointerDown));
defineExpose({ open });
</script>

<template>
  <div ref="control" class="account-control">
    <button v-if="!auth.state.user" class="header-account-login" aria-label="登录或注册账号" @click="open">
      <span>登录</span>
      <Icon name="arrow" :size="15" />
    </button>
    <template v-else>
      <button
        class="header-account-user"
        :aria-expanded="expanded"
        :aria-label="`账号 ${auth.state.user.username}`"
        @click="expanded = !expanded"
      >
        <span class="account-avatar">{{ auth.state.user.username[0]?.toUpperCase() }}</span>
        <strong>{{ auth.state.user.username }}</strong>
        <Icon name="down" :size="13" />
      </button>
      <div v-if="expanded" class="account-dropdown">
        <strong>{{ auth.state.user.username }}</strong>
        <span>已连接账号 · 作品云端同步保存</span>
        <p v-if="auth.state.error" role="alert">{{ auth.state.error }}</p>
        <button :disabled="auth.state.busy" @click="open">切换或重新登录</button>
        <button :disabled="auth.state.busy" @click="logout">
          <Icon name="arrow" :size="15" />
          <span>{{ auth.state.busy ? '正在退出…' : '退出登录' }}</span>
        </button>
      </div>
    </template>

    <dialog
      ref="dialog"
      class="workbench-dialog account-dialog"
      aria-labelledby="account-dialog-title"
      @close="password = ''; confirmation = ''"
      @click.self="dialog?.close()"
    >
      <div class="dialog-head">
        <div class="account-dialog-brand">
          <img src="/assets/brand/cat-muse-logo.png" alt="" width="28" height="28">
          <h2 id="account-dialog-title">{{ mode === 'login' ? '登录映想漫画' : '创建账号' }}</h2>
        </div>
        <button type="button" class="dialog-close" aria-label="关闭登录窗口" @click="dialog?.close()">
          <Icon name="close" :size="16" />
        </button>
      </div>
      <div class="dialog-body">
        <div class="account-mode-tabs">
          <button type="button" :class="{ active: mode === 'login' }" @click="mode = 'login'; formError = ''; auth.state.error = ''">登录</button>
          <button type="button" :class="{ active: mode === 'register' }" @click="mode = 'register'; formError = ''; auth.state.error = ''">注册</button>
        </div>
        <form @submit.prevent="submit">
          <label>
            账号
            <input
              v-model="username"
              autocomplete="username"
              autocapitalize="none"
              spellcheck="false"
              pattern="[A-Za-z0-9_]{3,32}"
              minlength="3"
              maxlength="32"
              required
              placeholder="3–32 位英文字母、数字或下划线"
            >
          </label>
          <label>
            密码
            <input
              v-model="password"
              type="password"
              :autocomplete="mode === 'login' ? 'current-password' : 'new-password'"
              minlength="12"
              maxlength="72"
              required
              placeholder="至少 12 个字符"
            >
          </label>
          <label v-if="mode === 'register'">
            确认密码
            <input
              v-model="confirmation"
              type="password"
              autocomplete="new-password"
              minlength="12"
              maxlength="72"
              required
              placeholder="再次输入密码"
            >
          </label>
          <p v-if="formError || auth.state.error" class="account-error" role="alert">{{ formError || auth.state.error }}</p>
          <button class="wb-button primary account-submit" type="submit" :disabled="auth.state.busy">
            <span>{{ auth.state.busy ? '正在处理…' : mode === 'login' ? '登录' : '注册并登录' }}</span>
            <Icon name="arrow" :size="16" />
          </button>
        </form>
      </div>
    </dialog>
  </div>
</template>
