# 🐜 Fine-Ants: Finance Done Properly

Fine-Ants is a minimalist, high-performance personal finance tracker designed to help you categorize and visualize your spending without the bloat. Built with a lightning-fast **Go (Fiber)** backend and a reactive **Svelte 5** frontend.

## ✨ Features

- **CSV Upload:** Drag and drop your bank statements to get started instantly.
- **Dual Modes:**
  - **List Mode:** A clean, chronological overview of all your transactions and running balances.
  - **Sort Mode:** An interactive, rapid-fire categorization interface to move through your "WIP" transactions using intuitive emoji-based categories.
- **Localized for AU:** Built-in support for AUD currency formatting and Australian date standards.
- **Privacy First:** Your financial data stays under your control, processed by your own local instance.

## 🛠️ Tech Stack

- **Frontend:** Svelte 5 (Runes), Tailwind CSS
- **Backend:** Go, Fiber Web Framework
- **Storage:** Integrated Datastore support

---

## 🚀 Getting Started

### Prerequisites
- [Go](https://go.dev/doc/install) (1.21+)
- [Node.js & npm](https://nodejs.org/)
- Python 3 (for the classifier microservice)

### Dev mode (Vite + Go API + classifier)
Runs the Go API (`-dev`, file store `fine-ants.dev`), Vite dev server, and the Python classifier together:
```bash
cd webapp
npm install
npm run dev:full
```
- Frontend: `http://localhost:5173` (proxies `/api` to Go)
- Go API: `http://localhost:8080`
- Classifier: `http://localhost:5050`

### Local "prod" mode (built frontend served by Go)
Builds the frontend and runs Go (`-local`, file store `fine-ants`) plus the classifier:
```bash
cd webapp
npm run build:start
```
Then open `http://localhost:8080` (Go serves `webapp/dist`).

To run without rebuilding:
```bash
cd webapp
npm run start:local
```

### Backend only
```bash
go mod tidy
go run . -dev -port 8080     # dev mode (file store: fine-ants.dev, no static frontend)
go run . -local -port 8080   # local prod mode (file store: fine-ants, serves webapp/dist)
go run . -port 8080          # cloud datastore
```

## 📖 Roadmap & "What it could be"

Fine-Ants is currently in its early stages (`v0.0.1`). Future plans include:

* [ ] **AI-Assisted Auto-Categorization:** Learning from your previous sorts to suggest categories for new uploads.
* [ ] **Data Visualization:** Monthly spend charts and category breakdowns.
* [ ] **Export Options:** Clean PDF or CSV exports of categorized data for tax time.
* [ ] **Multi-Bank Support:** Pre-configured parsers for major Australian financial institutions.

---

## 📄 License

Copyright (C) 2026 - **David Sutton** ([dsutton1202@gmail.com](mailto:dsutton1202@gmail.com))
Distributed under the **GNU General Public License v3**. See `LICENSE` for more information.

---

*Finance shouldn't be a chore. Do it properly with Fine-Ants.*
