# Demo Setup Guide

## 1. Start the Backend

```bash
cd ag-partic-backend
docker compose up --build
```

The backend stack includes:
- **API** — served via Nginx reverse proxy
- **PostgreSQL** — primary database
- **MySQL** — Klaviyo integration database
- **Temporal** — workflow engine + UI
- **Vault** — secrets management
- **phpMyAdmin** — MySQL web UI

To run in the background (detached):

```bash
docker compose up --build -d
```

To stop:

```bash
docker compose down
```

---

## 2. Start the Frontend

```bash
cd ag-partic-frontend
npm install        # first time only
npm run dev -- --host
```

The `--host` flag binds Vite to all network interfaces so it is reachable via the public URL.

---

## 3. Access Links

| Service      | URL                                        |
|--------------|--------------------------------------------|
| Frontend     | http://207.244.252.67:5174                 |
| phpMyAdmin   | http://207.244.252.67:8181                 |


> **phpMyAdmin credentials** (defaults): user `klaviyo_user` / password `klaviyo_password`
