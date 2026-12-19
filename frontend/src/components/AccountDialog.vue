<template>
  <dialog
    ref="dialog"
    class="fs-signin"
    aria-labelledby="account-title"
    @close="onClose"
    @cancel.prevent="cancel"
    @click.self="cancel"
  >
    <form @submit.prevent="submit">
      <div class="fs-row">
        <img width="36" height="36" src="/finsight.svg" alt="" />
        <button type="button" aria-label="关闭登录" class="fs-icon" @click="cancel"><X /></button>
      </div>
      <h2 id="account-title">{{ registerMode ? '创建个人账号' : '登录 FinSight' }}</h2>
      <p>
        {{
          ['document', 'reconcile'].includes(target)
            ? '登录后可核对自己的年报。文件和原稿不会加入知识库或报告库。'
            : target
              ? '研究任务和报告会保存在你的个人空间。'
              : '登录后可生成研究报告、追踪任务和管理知识库。'
        }}
      </p>
      <label
        >用户名<input
          ref="first"
          v-model.trim="name"
          required
          maxlength="48"
          autocomplete="username"
          placeholder="请输入用户名"
      /></label>
      <label v-if="registerMode"
        >邮箱（选填）<input
          v-model.trim="email"
          type="email"
          maxlength="128"
          autocomplete="email"
          placeholder="you@example.com"
      /></label>
      <label
        >密码<input
          v-model="password"
          required
          type="password"
          minlength="6"
          maxlength="128"
          :autocomplete="registerMode ? 'new-password' : 'current-password'"
          placeholder="至少 6 个字符"
      /></label>
      <p v-if="error" class="fs-error" role="alert">{{ error }}</p>
      <button class="fs-btn fs-primary" :disabled="busy || !name" type="submit">
        {{ busy ? '正在验证…' : registerMode ? '注册并登录' : '登录' }}
      </button>
      <button class="fs-link" type="button" :disabled="busy" @click="switchMode">
        {{ registerMode ? '已有账号，去登录' : '没有账号？创建个人账号' }}
      </button>
    </form>
  </dialog>
</template>
<script setup>
import { nextTick, ref } from 'vue'
import { X } from 'lucide-vue-next'
import { login, register } from '../services/api'

const emit = defineEmits(['authenticated', 'cancel'])
const dialog = ref(null)
const first = ref(null)
const target = ref('')
const name = ref('')
const email = ref('')
const password = ref('')
const registerMode = ref(false)
const error = ref('')
const busy = ref(false)

function switchMode() {
  registerMode.value = !registerMode.value
  error.value = ''
  nextTick(() => first.value?.focus())
}
function open(next = '') {
  target.value = next
  error.value = ''
  dialog.value.showModal()
  nextTick(() => first.value?.focus())
}
function cancel() {
  if (!busy.value) dialog.value.close()
}
function onClose() {
  name.value = ''
  email.value = ''
  password.value = ''
  error.value = ''
  registerMode.value = false
  if (dialog.value.returnValue !== 'ok') emit('cancel')
  dialog.value.returnValue = ''
}
async function submit() {
  if (busy.value || !name.value) return
  busy.value = true
  error.value = ''
  try {
    const user = registerMode.value
      ? await register(name.value, email.value || null, password.value)
      : await login(name.value, password.value)
    dialog.value.close('ok')
    emit('authenticated', user, target.value)
  } catch (e) {
    error.value =
      {
        'Invalid username or password': '用户名或密码不正确，请重新输入。',
        'Username already exists': '用户名已被使用。可以登录或改用其他名称。',
        'User disabled': '此账号已停用，请联系管理员。',
      }[e.message] || e.message
  } finally {
    busy.value = false
  }
}
defineExpose({ open })
</script>
<style scoped>
.fs-signin {
  margin: auto;
  width: min(410px, calc(100% - 32px));
  border: none;
  color: var(--fs-ink);
  padding: 0;
  background: #fff;
  border-radius: 16px;
}
.fs-signin form {
  padding: 30px;
}
.fs-signin h2 {
  font-size: 23px;
  font-weight: 650;
  letter-spacing: -0.6px;
  margin-block: 22px 6px;
}
.fs-signin p {
  font-size: 14px;
  color: var(--fs-muted);
  line-height: 1.65;
}
.fs-signin label {
  display: block;
  font-size: 14px;
  font-weight: 550;
  margin-block: 17px 0;
}
.fs-signin input {
  display: block;
  width: 100%;
  padding: 12px;
  font-weight: 400;
  border-radius: 7px;
  border: 1px solid var(--fs-edge);
  margin-top: 6px;
}
.fs-signin .fs-btn {
  margin: 24px auto 16px;
  width: 100%;
  height: 45px;
}
.fs-signin .fs-link {
  display: block;
  margin: auto;
}
.fs-signin p.fs-error {
  margin-top: 15px;
  color: var(--fs-wrong);
}
</style>
