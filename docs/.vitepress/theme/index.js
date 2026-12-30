import DefaultTheme from 'vitepress/theme'
import Shot from './Shot.vue'
import Widgets from './Widgets.vue'
import './lys.css'
import './shot.css'
import './widgets.css'

export default {
  extends: DefaultTheme,
  enhanceApp({ app }) {
    app.component('Shot', Shot)
    app.component('Widgets', Widgets)
  },
}
