<template>
  <div class="grid grid--one-column">
    <div
      v-if="auth.loading"
      class="grid__item"
    >
      Loading...
    </div>
    <div
      v-else-if="!auth.user"
      class="grid__item"
    >
      Unable to load profile.
    </div>
    <template v-else>
      <!-- Profile info + preferences summary -->
      <div class="grid__item">
        <h1>{{ auth.user.name }}</h1>
        <h2>Profile</h2>
        <dl class="profile-info">
          <dt>Name</dt>
          <dd>{{ auth.user.name }}</dd>
          <dt>Email</dt>
          <dd>{{ auth.user.email }}</dd>
          <dt>Member Since</dt>
          <dd>{{ formatDate(auth.user.created_on, 'shortDate') }}</dd>
        </dl>
      </div>

      <!-- Appearance -->
      <div class="grid__item">
        <h3>Appearance</h3>

        <label class="section-label">Theme</label>
        <div class="theme-selector">
          <div class="theme-selector__group">
            <span class="theme-selector__group-label">Colors</span>
            <div class="theme-colors">
              <button
                v-for="theme in colorThemes"
                :key="theme.id"
                class="theme-colors__swatch"
                :class="{ 'theme-colors__swatch--selected': selectedThemeColor === theme.id }"
                :style="{ background: theme.swatch }"
                :title="theme.name"
                @click="selectThemeColor(theme.id)"
              >
                <span class="theme-colors__label">{{ theme.name }}</span>
              </button>
            </div>
          </div>
          <div class="theme-selector__group">
            <span class="theme-selector__group-label">Named Themes</span>
            <div class="theme-colors">
              <button
                v-for="theme in namedThemes"
                :key="theme.id"
                class="theme-colors__swatch theme-colors__swatch--named"
                :class="{ 'theme-colors__swatch--selected': selectedThemeColor === theme.id }"
                :style="{ background: theme.swatch }"
                :title="theme.name"
                @click="selectThemeColor(theme.id)"
              >
                <span class="theme-colors__label">{{ theme.name }}</span>
              </button>
            </div>
          </div>
        </div>

        <div
          class="setting-row"
          :class="{ 'setting-row--disabled': !isColorTheme }"
        >
          <label class="setting-row__label">Accent Color</label>
          <div class="hue-slider">
            <input
              type="range"
              min="0"
              max="360"
              :value="accentHue"
              class="hue-slider__input"
              :style="{ background: accentHueTrack }"
              @input="onAccentHueInput"
              @change="saveAccentHue"
            />
            <div class="hue-slider__swatches">
              <div
                class="hue-slider__swatch"
                :style="{ background: accentPreview }"
                title="Accent"
              ></div>
              <div
                class="hue-slider__swatch hue-slider__swatch--companion"
                :style="{ background: secondaryPreview }"
                title="Secondary"
              ></div>
              <div
                class="hue-slider__swatch hue-slider__swatch--companion"
                :style="{ background: tertiaryPreview }"
                title="Tertiary"
              ></div>
              <div
                class="hue-slider__swatch hue-slider__swatch--companion"
                :style="{ background: infoPreview }"
                title="Info"
              ></div>
              <div
                class="hue-slider__swatch hue-slider__swatch--companion"
                :style="{ background: subtlePreview }"
                title="Subtle"
              ></div>
            </div>
            <span class="hue-slider__value">{{ accentHue }}°</span>
          </div>
        </div>

        <div class="setting-row">
          <label
            class="setting-row__label"
            for="dark-mode"
            >Dark Mode</label
          >
          <input
            id="dark-mode"
            v-model="darkMode"
            type="checkbox"
            @change="saveDarkMode"
          />
        </div>

        <label class="section-label">Font</label>
        <div class="font-selector">
          <button
            v-for="font in availableFonts"
            :key="font.id"
            class="font-selector__option"
            :class="{
              'font-selector__option--selected': selectedFont === font.id,
              'font-selector__option--mono': font.category === 'monospace',
              'font-selector__option--sans': font.category === 'sans-serif',
            }"
            :style="{ fontFamily: font.cssFontFamily }"
            @click="selectFont(font.id)"
          >
            <span class="font-selector__name">{{ font.name }}</span>
            <span class="font-selector__preview">The quick brown fox jumps over the lazy dog</span>
            <span class="font-selector__tag">{{ font.category === 'monospace' ? 'mono' : 'sans' }}</span>
          </button>
        </div>
      </div>

      <!-- Timezone -->
      <div class="grid__item">
        <h3>Timezone</h3>
        <p class="setting-description">
          Every date is shown in this zone, and "today" is today here. Until you choose one, it is the zone of the browser you first signed
          in from.
        </p>
        <NeuSelect
          :model-value="selectedTimezone"
          data-testid="profile-timezone-select"
          :options="timezoneOptions"
          @update:model-value="selectTimezone"
        />
      </div>

      <!-- Sidebar Order -->
      <div class="grid__item">
        <h3>Sidebar Order</h3>
        <p class="setting-description">Drag to reorder the sidebar navigation links.</p>
        <draggable
          :list="sidebarLinks"
          item-key="to"
          handle=".sidebar-order__drag-handle"
          ghost-class="sidebar-order__ghost"
          :animation="150"
          class="sidebar-order"
          @end="onSidebarDragEnd"
        >
          <template #item="{ element: link }">
            <div class="sidebar-order__item">
              <div class="sidebar-order__drag-handle">
                <i class="fa-solid fa-grip-vertical"></i>
              </div>
              <i
                :class="link.icon"
                class="sidebar-order__icon"
              ></i>
              <span class="sidebar-order__label">{{ link.label }}</span>
            </div>
          </template>
        </draggable>
      </div>
    </template>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, onMounted } from 'vue'
import { useAuthStore } from '@/stores/auth'
import { useNotifications } from '@/composables/useNotifications'
import {
  applyTheme,
  applyFont,
  applyAccentHue,
  defaultAccentHue,
  defaultFontId,
  defaultThemeHue,
  defaultThemeId,
  fonts,
  roleColor,
  themes,
  type ColorRole,
} from '@/composables/useTheme'
import { ApiError } from '@/api/errors'
import { allMainLinks, orderedMainLinks, type NavLink } from '@/components/sidebarLinks'
import draggable from 'vuedraggable'
import { formatDate } from '@/composables/formatDate'
import { displayZone } from '@/composables/displayZone'
import { zoneOptions } from '@/composables/zoneOptions'
import { browserTimezone } from '@/composables/useWallClock'
import NeuSelect from '@/components/NeuSelect.vue'

const auth = useAuthStore()
const { show: notify } = useNotifications()

const selectedTimezone = computed(() => displayZone())
const timezoneOptions = computed(() => zoneOptions(browserTimezone(), selectedTimezone.value, 'this browser'))

const colorThemes = themes.filter((t) => t.type === 'color')
const namedThemes = themes.filter((t) => t.type === 'named')

const selectedThemeColor = ref(auth.preferences?.theme_color ?? defaultThemeId)
const darkMode = ref(auth.preferences?.dark_mode ?? true)
const selectedFont = ref((auth.preferences?.font_family as string) ?? defaultFontId)
const accentHue = ref(Number(auth.preferences?.custom_accent_hue) || defaultAccentHue)
const isColorTheme = computed(() => {
  const t = themes.find((th) => th.id === selectedThemeColor.value)
  return t?.type === 'color' && t.id !== 'random'
})
const baseHue = computed(() => {
  const t = themes.find((th) => th.id === selectedThemeColor.value)
  return t?.hue ?? defaultThemeHue
})
const preview = (role: ColorRole) => roleColor(role, { baseHue: baseHue.value, accentHue: accentHue.value })
const accentPreview = computed(() => preview('accent'))
const secondaryPreview = computed(() => preview('secondary'))
const tertiaryPreview = computed(() => preview('tertiary'))
const infoPreview = computed(() => preview('info'))
const subtlePreview = computed(() => preview('subtle'))
// The slider's track runs the accent role around the hue circle
const accentHueTrack = computed(() => {
  const stops = [0, 60, 120, 180, 240, 300, 360].map((hue) => roleColor('accent', { baseHue: baseHue.value, accentHue: hue }))
  return `linear-gradient(to right, ${stops.join(', ')})`
})
const availableFonts = [...fonts].sort((a, b) => a.name.localeCompare(b.name))

// Sidebar ordering — vuedraggable mutates sidebarLinks directly via :list
const sidebarLinks = ref<NavLink[]>([])

async function onSidebarDragEnd() {
  const order = sidebarLinks.value.map((link) => link.to)
  try {
    await auth.updatePreferences({ sidebar_order: order })
  } catch (e) {
    const detail = e instanceof ApiError ? e.userMessage : String(e)
    notify(`Failed to update sidebar order: ${detail}`, 'error')
  }
}

async function selectThemeColor(themeId: string) {
  selectedThemeColor.value = themeId
  applyTheme(themeId)
  try {
    await auth.updatePreferences({ theme_color: themeId })
    const theme = themes.find((t) => t.id === themeId)
    notify(`Theme set to ${theme?.name ?? themeId}`, 'success')
  } catch (e) {
    const detail = e instanceof ApiError ? e.userMessage : String(e)
    notify(`Failed to update theme: ${detail}`, 'error')
  }
}

async function saveDarkMode() {
  try {
    await auth.updatePreferences({ dark_mode: darkMode.value })
    notify(`Dark mode ${darkMode.value ? 'enabled' : 'disabled'}`, 'success')
  } catch (e) {
    const detail = e instanceof ApiError ? e.userMessage : String(e)
    notify(`Failed to update dark mode: ${detail}`, 'error')
  }
}

function onAccentHueInput(event: Event) {
  const value = Number((event.target as HTMLInputElement).value)
  accentHue.value = value
  applyAccentHue(value)
}

async function saveAccentHue() {
  try {
    await auth.updatePreferences({ custom_accent_hue: accentHue.value })
    notify(`Accent color updated`, 'success')
  } catch (e) {
    const detail = e instanceof ApiError ? e.userMessage : String(e)
    notify(`Failed to update accent: ${detail}`, 'error')
  }
}

async function selectTimezone(zone: string) {
  try {
    await auth.updatePreferences({ timezone: zone })
    notify(`Timezone set to ${zone}`, 'success')
  } catch (e) {
    const detail = e instanceof ApiError ? e.userMessage : String(e)
    notify(`Failed to update timezone: ${detail}`, 'error')
  }
}

async function selectFont(fontId: string) {
  selectedFont.value = fontId
  applyFont(fontId)
  try {
    await auth.updatePreferences({ font_family: fontId })
    const font = availableFonts.find((f) => f.id === fontId)
    notify(`Font set to ${font?.name ?? fontId}`, 'success')
  } catch (e) {
    const detail = e instanceof ApiError ? e.userMessage : String(e)
    notify(`Failed to update font: ${detail}`, 'error')
  }
}

onMounted(async () => {
  if (!auth.user) {
    await auth.fetchCurrentUser()
  }
  // Sync local state with loaded preferences
  if (auth.preferences) {
    selectedThemeColor.value = auth.preferences.theme_color
    darkMode.value = auth.preferences.dark_mode
    if (auth.preferences.font_family) {
      selectedFont.value = auth.preferences.font_family as string
    }
    if (auth.preferences.custom_accent_hue) {
      accentHue.value = Number(auth.preferences.custom_accent_hue)
    }
    sidebarLinks.value = orderedMainLinks(auth.preferences.sidebar_order as string[] | undefined)
  } else {
    sidebarLinks.value = [...allMainLinks]
  }
})
</script>

<style lang="scss" scoped>
@use 'components/buttons';

.profile-info {
  display: inline-grid;
  grid-template-columns: auto auto;
  gap: var(--space-2xs) var(--space-3xl);
  margin-top: var(--space-s);
  text-align: left;
}

.profile-info dt {
  color: var(--clr-gray-400);
  font-weight: 600;
}

.profile-info dd {
  margin: 0;
  color: var(--clr-gray-200);
}

.setting-row {
  display: flex;
  align-items: center;
  gap: var(--space-m);
  margin-top: var(--space-s);
  margin-bottom: var(--space-s);
}

.section-label {
  display: block;
  font-size: var(--fs-500);
  font-weight: 700;
  color: var(--clr-gray-300);
  margin-top: var(--space-m);
  margin-bottom: var(--space-s);
}

.setting-row__label {
  min-width: 8rem;
  color: var(--clr-gray-400);
  font-weight: 600;
}

.setting-description {
  color: var(--clr-gray-400);
  margin-bottom: var(--space-s);
}

/* Theme color swatches */
.theme-colors {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: var(--space-xs);
}

.theme-colors__swatch {
  @include buttons.neu-button($active-class: '--selected', $hover-transform: scale(1.1), $pressed-transform: scale(0.98));
  height: 3rem;
  display: flex;
  align-items: center;
  justify-content: center;
  overflow: hidden;
}

.theme-colors__label {
  font-size: var(--fs-400);
  color: var(--clr-gray-100);
  font-weight: 500;
  text-transform: capitalize;
}

.theme-colors__swatch--named {
  padding: var(--space-3xs) var(--space-2xs);
}

/* Hue slider */
.hue-slider {
  display: flex;
  align-items: center;
  gap: var(--space-s);
}

.hue-slider__input {
  width: 16rem;
  height: 0.5rem;
  appearance: none;
  border-radius: var(--radius-sm);
  cursor: pointer;
}

.hue-slider__input::-webkit-slider-thumb {
  appearance: none;
  width: 1rem;
  height: 1rem;
  border-radius: var(--radius-circle);
  background: white;
  border: 2px solid var(--clr-gray-600);
  cursor: grab;
}

.hue-slider__swatches {
  display: flex;
  align-items: center;
  gap: var(--space-3xs);
}

.hue-slider__swatch {
  width: 2rem;
  height: 2rem;
  border-radius: var(--radius-default);
  border: 2px solid var(--clr-gray-600);
}

.hue-slider__swatch--companion {
  width: 1.25rem;
  height: 1.25rem;
  border-radius: var(--radius-sm);
  border-width: 1px;
}

.hue-slider__value {
  font-size: var(--fs-300);
  color: var(--clr-gray-400);
  min-width: 3rem;
}

/* Theme selector layout */
.theme-selector {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: var(--space-m);
}

.theme-selector__group-label {
  font-size: var(--fs-200);
  color: var(--clr-gray-500);
  text-transform: uppercase;
  letter-spacing: 0.05em;
  margin-bottom: var(--space-3xs);
  display: block;
}

/* Font selector */
.font-selector {
  display: flex;
  flex-direction: column;
  gap: var(--space-2xs);
}

.font-selector__option {
  @include buttons.neu-button($active-class: '--selected', $hover-transform: scale(1.1), $pressed-transform: scale(0.98));
  display: flex;
  align-items: center;
  gap: var(--space-s);
  padding: var(--space-s) var(--space-m);
  min-height: 3.5rem;
  text-align: left;
  color: var(--clr-accent);
}

.font-selector__name {
  font-weight: 700;
  min-width: 9rem;
  color: var(--clr-gray-100);
  font-size: var(--fs-400);
}

.font-selector__preview {
  flex: 1;
  font-size: var(--fs-400);
  color: var(--clr-gray-400);
}

.font-selector__tag {
  font-size: var(--fs-200);
  color: var(--clr-gray-500);
  text-transform: uppercase;
  letter-spacing: 0.05em;
}

/* Sidebar order */
.sidebar-order {
  display: flex;
  flex-direction: column;
  gap: var(--space-3xs);
}

.sidebar-order__item {
  display: flex;
  align-items: center;
  gap: var(--space-s);
  padding: var(--space-2xs) var(--space-s);
  border-radius: var(--radius-default);
  box-shadow: var(--shadow-card);
  transition: box-shadow var(--transition-medium) ease;

  &:hover {
    box-shadow: var(--shadow-card-hover);
  }
}

.sidebar-order__drag-handle {
  flex-shrink: 0;
  display: flex;
  align-items: center;
  justify-content: center;
  width: 20px;
  cursor: grab;
  color: var(--clr-gray-500);
  font-size: 0.75rem;
  opacity: 0.4;
  transition: opacity var(--transition-default) ease;

  .sidebar-order__item:hover & {
    opacity: 1;
  }

  &:active {
    cursor: grabbing;
  }
}

.sidebar-order__icon {
  width: 1.25em;
  text-align: center;
  flex-shrink: 0;
  color: var(--clr-accent);
}

.sidebar-order__label {
  flex: 1;
  font-weight: 500;
}

.sidebar-order__ghost {
  opacity: 0.3;
}

.setting-row--disabled {
  opacity: 0.35;
  pointer-events: none;
}
</style>
