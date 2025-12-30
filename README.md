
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
PORT=3000 # Http port

# Security
WEBHOOK_TOKEN=your_secret_token   # validates incoming metabase POST requests

# Slack
SLACK_WEBHOOK_URL=https://hooks.slack.com/services/XXXXX/YYYY/ZZZZ
