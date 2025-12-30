
---

## 🧰 Requirements

| Component | Version |
|-----------|---------|
| Go        | 1.21+   |
| Metabase  | Alerts Webhooks Enabled |
| Slack (optional) | Webhook URL or bot token |

---

## ⚙️ Environment Variables

Create `.env` file (or set variables in container / secrets manager):

```env
APP_PORT=8080
APP_ENV=production

# Security
WEBHOOK_TOKEN=your_secret_token   # validates incoming POST requests

# Slack (optional)
SLACK_WEBHOOK_URL=https://hooks.slack.com/services/XXXXX/YYYY/ZZZZ
SLACK_CHANNEL=#alerts
