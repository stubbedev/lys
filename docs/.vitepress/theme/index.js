import Theme from 'lys-docs-theme/theme'
import Shot from './Shot.vue'
import Widgets from './Widgets.vue'
import './shot.css'
import './widgets.css'

export default {
  extends: Theme,
  enhanceApp({ app }) {
    app.component('Shot', Shot)
    app.component('Widgets', Widgets)
  },
}
