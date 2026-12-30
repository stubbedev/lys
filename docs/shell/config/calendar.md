---
title: calendar
outline: [2, 3]
---

# calendar

<div v-pre>

The Calendar application.

## General

| Field | Type | Default | Description |
|---|---|---|---|
| `show-work-hours` | bool | `false` | Shade the hours outside `work-hours` in the day and week views, as weekends are. |
| `work-hours` | [`WorkHours`](/shell/config/types#work-hours) | `{...}` | When a working day begins (`from`) and ends (`to`), as HH:MM. Times to meet are only proposed within them. |
| `second-time-zone` | [`TimeZone`](/shell/config/types#time-zone) | `""` | A second time zone, such as `America/New_York`, whose hours stand beside your own in the day and week views. Empty for none. |
| `week-numbers` | bool | `false` | Number the weeks in the month view and in the small months. |
| `event-reminder` | [`CalendarReminder`](/shell/config/types#calendar-reminder) | `"none"` | When new events remind you, unless you choose otherwise for one. Those of whole days do at 9 in the morning, of the day itself or of the day so many days before. |
| `todo-reminder` | [`CalendarReminder`](/shell/config/types#calendar-reminder) | `"none"` | When new todos with a day remind you, unless you choose otherwise for one. Those without a time do at 9 in the morning, of the day itself or of the day so many days before. |

## Default configuration

```yaml
calendar:
  show-work-hours: false
  work-hours:
    from: 09:00
    to: 17:00
  second-time-zone: ""
  week-numbers: false
  event-reminder: none
  todo-reminder: none
```


</div>
