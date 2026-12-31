<p align="center"><img src="web/static/icon.svg" width="72" alt="Counterfoil logo"></p>
<h1 align="center">Counterfoil: MindStudio alternative in Go</h1>
<p align="center">Self-hosted no-code builder for small apps that you give to colleagues and customers: a few questions, exact steps, a result page. With or without a language model.<br>Full source code: public site, app editor, team roles, billing, support desk and admin.</p>

![A finished visit: the price of a move with its parts, and the visitor's answers on the counterfoil](docs/screenshots/result.jpg)

## What it does

MindStudio is a commercial, hosted platform on which people build AI agents and small apps in a visual editor and publish them for others, without programming. Counterfoil takes one part of that idea and rebuilds it as software you run yourself: **the small app for other people**. "What will my move cost?" "How many days of leave does this take?" "Do the house rules allow my dog?"

Somebody who knows the work builds a guided form or a conversation, tests it with invented visitors, has a colleague look at it, and hands out a link. Whoever hands out a ticket keeps the counterfoil: each app has a purpose, a person who answers for it, and a date when it was last checked.

It is not a copy. There are no autonomous agents, no scheduled jobs, no browser extension and no marketplace of models or integrations.

### Build

- **Editor with the real page beside it.** Screens on the left, a plain form in the middle, the visitor's page on the right. It changes while you type
- **Questions**: short and long text, number, one or several of several, yes or no, date, e-mail address, document to read, file to hand over. With limits, decimals, help and conditions
- **Exact steps**: calculate, look up in a table, rows that fit, choose by conditions, put a text together, find in papers. Decimals are exact fractions, and conditions can only look back, so nothing runs in circles
- **Steps that leave the server**: ask a language model, read a value from an allowed address, pass values on as a signed message
- **Several endings**, with large values, texts and tables
- **Ten finished starters**: travel expenses, moving quote, leave check, complaint reply, course finder, returns, job advert, house rules, IT help, event registration. Prices and rules in them are invented
- **Papers and tables**: every finding names its paper, heading and line
- Import and export of an app as one file

### Release and answer for it

- **Examples**: invented visitors and what has to come out. A version is released only when all pass
- **Second look**: whoever worked on a version, or on a table it uses, cannot release it while another manager could. The page shows what visitors will notice
- **Versions**: people in the middle finish with the version they began with. Going back takes one click
- **A visitor's criticism becomes an example** for the next version, if the visitor allows it. It disappears when the visitor deletes the answers
- **Window** with all open apps, their purpose, person and last check, and a reminder when a check is due

### Give away

- By link, on the websites you name, through the API, to people on a list of mail addresses (with a code), or only to signed-in colleagues
- Six paper colours, five languages for the fixed texts (English, German, Spanish, Bengali, Arabic) and your own translations side by side
- Result page to copy, print, save as a Word document, or keep behind a private link
- **Limits** per visitor and day, per day, and a monthly ceiling for the language model, with a friendly page when they are reached
- **Numbers**: how many reached each page and where they gave up. Daily counts only

## What visitors can rely on

| | |
| --- | --- |
| Before the start | The first page says who reads the answers, for how long they are kept, which systems receive them, and whether a model is asked |
| Who reads | Nobody, managers, or the team of the app. The choice at the start of a visit stays with that visit |
| Private link | Only its hash is stored. Wrong, expired and deleted links look the same |
| Deletion | One button removes answers, files, steps, result and any example made from them. Otherwise it happens by itself after the chosen number of days |
| Tracking | No cookies on visitor pages, no other services |
| Hidden fields | Only questions that this visitor can see are read. Later pages cannot be opened early, and old pages do not overwrite newer answers |
| Changes | If an answer changes, answers that depend on it are asked again |

## Screenshots

| Editor with the live page | Questions as a visitor sees them |
| --- | --- |
| ![Editor](docs/screenshots/editor.jpg) | ![Questions](docs/screenshots/ask.jpg) |
| **Release: check, examples, second look** | **Where people give up** |
| ![Release](docs/screenshots/versions.jpg) | ![Numbers](docs/screenshots/numbers.jpg) |
| **An answer with its place** | **The same app in Arabic** |
| ![House rules](docs/screenshots/chat.jpg) | ![Arabic](docs/screenshots/ar.jpg) |
| **Window of the company** | **Overview** |
| ![Window](docs/screenshots/window.jpg) | ![Overview](docs/screenshots/dash.jpg) |
| **An answer for the team** | **Public site** |
| ![Answer](docs/screenshots/answer.jpg) | ![Home](docs/screenshots/home.jpg) |
| **Billing** | **Administration** |
| ![Billing](docs/screenshots/billing.jpg) | ![Administration](docs/screenshots/admin.jpg) |

## Put an app on a website

```html
<script src="https://apps.example.com/embed.js" data-app="ADDRESS-OF-THE-APP" data-title="What will my move cost?" data-height="760"></script>
```

Add the website under **Sharing** and release the app. Browsers refuse to show it in a frame on any other website. The panel can never be framed.

## API

```bash
# the questions of an app
curl http://127.0.0.1:8080/api/v1/apps/1 -H "Authorization: Bearer $API_KEY"

# fill it in; the day must lie in the future
curl -X POST http://127.0.0.1:8080/api/v1/apps/1/run \
  -H "Authorization: Bearer $API_KEY" -H "Content-Type: application/json" \
  -d '{"language":"en","answers":{"size":"two","floor":3,"lift":"no","km":18,"day":"2031-05-30","extras":["boxes"]}}'

# where people stop, last 30 days
curl "http://127.0.0.1:8080/api/v1/apps/1/numbers?days=30" -H "Authorization: Bearer $API_KEY"
```

Results can be read again and deleted. Tables, papers and connections have addresses too. The page `/docs` of your installation shows all of it, with a sample that checks the signature of messages.

## Business features in every workspace

| Area | What is included |
| --- | --- |
| Public site | Home, features, pricing, about, FAQ, blog, contact, status, API docs, terms, privacy, sitemap |
| Accounts | Sign-up, sign-in, password reset, device list, rate limits |
| Teams | Several workspaces per user, email invitations, seat limits |
| Billing | Plans with enforced limits, invoices, manual payment approval, Stripe Checkout with signed webhooks |
| Support | Ticket threads between customers and staff |
| API | REST API, scoped keys (read-only or read and write), 120 requests a minute per key |
| Data | Search, filters and CSV export in every module |
| Administration | Users, workspaces, invoices, support desk, messages, blog, email log, audit log, settings |
| Live updates | Notifications over server-sent events |

## Roles

| Role | Access |
| --- | --- |
| Owner | Everything in the workspace, including plan and payments |
| Manager | Second look, release, pause and delete apps, connections, answers opened to managers and their export, team, API keys, model, activity log |
| Editor | Build and try apps, tables, papers, examples and translations. Answers only of apps that open them to the team |
| Viewer | Look at apps, tables, papers, numbers and the window, and use apps for colleagues. No answers of visitors |
| Support (platform) | Users and workspaces (read), tickets, contact messages |
| Administrator (platform) | The whole installation |

## Quick start

You need Go 1.27 or newer, or Docker.

```bash
git clone https://github.com/imranbru99/mindstudio-alternative-source-code.git
cd mindstudio-alternative-source-code
go run . -demo
```

Open http://127.0.0.1:8080 and sign in with `owner@demo.test` and `demo-pass-2026`. The same password works for `admin@`, `support@`, `manager@`, `editor@` and `viewer@demo.test`. The `-demo` flag is for local testing only.

### Production

```bash
cp .env.example .env
# set BASE_URL, ADMIN_EMAIL and ADMIN_PASSWORD in .env
docker compose up -d --build
```

Put a reverse proxy with HTTPS in front of port 8080 and set `TRUST_PROXY=true` in `.env`, so that limits count each visitor and not the proxy. The proxy has to add the visitor's address to `X-Forwarded-For`, and port 8080 should be reachable only through it. Back up the `data` volume: it holds the database and the encryption key.

## Connecting a language model

Only steps of the kind **Ask a language model** use one. Without a model, choices follow the words that you wrote down for them and texts are the ones you prepared. The result page says so. Everything else works the same.

It can be any service with an OpenAI-compatible chat interface, including Ollama and similar programs on your own hardware. The model gets your task, the values you ticked and the passages that were found, as data. It has no tools. It can only fill in the fields you named, and an answer in another form is asked for once more and then refused. Sentences without a valid passage number are left out of cited answers.

Each request counts with the price you set against the monthly ceiling before it is sent. Three requests per workspace run at the same time, eight on the whole server. A request that was out when the server stopped is not sent again.

Set it for the whole server with `LLM_BASE_URL`, `LLM_API_KEY` and `LLM_MODEL`, or per workspace under **Settings**. Keys are stored encrypted with AES-GCM.

To let workspaces use a model or a connection on a private address, set `ALLOW_PRIVATE_NETWORK=true`. It is off by default so that users cannot reach your internal network.

## Technology

- Go with the standard library HTTP server, router and templates
- SQLite in WAL mode through a pure Go driver, so there is no CGO and no separate database
- Server-rendered pages with a small amount of plain JavaScript, no front-end build step
- One binary with every template and asset embedded
- PBKDF2 password hashing, cross-origin request protection, content security policy, private-address blocking for outgoing requests

```
main.go              start-up and shutdown
internal/platform    accounts, roles, billing, support, administration, module engine
internal/agent       model client and network safety
internal/calc        exact numbers, dates, tables and formulas
internal/flow        apps without a database: questions, steps, endings, checks, examples, documents
internal/app         editor, versions, visits, answers, numbers, API
web                  templates, styles, scripts
```

Run the checks with `go vet ./... && go test ./...`.

## Known limits

- **Tested with stand-ins for the language model, the mail server and other systems,** not with real services. Try your own model with the examples before you release.
- A model can write something wrong in the right form. The check covers the form and the passage number, not whether a sentence is true. Decide prices, rights and deadlines with exact steps.
- Papers are searched by words and simple endings, not by meaning. Languages without spaces between words are found badly.
- "Nobody reads the answers" is a rule of this software. Whoever runs the server can open the database, and your backups keep deleted answers until you delete the backups.
- Limits per visitor count internet addresses, in memory. Offices share one limit, and a restart begins a new count. Limits per day and the ceiling for the model are kept in the database.
- The ceiling uses the price per request that you enter, not the bill of your provider.
- German, Spanish, Bengali and Arabic texts were not reviewed by native speakers.
- Uploaded files are recognised by their first bytes and offered as downloads only. They are not scanned for viruses.
- Pages were looked at in Chrome on Linux, at desktop and phone width, and with double text size. Forms were operated with the keyboard. Other browsers and screen readers were not tested.
- One server process per database. SQLite suits small and medium teams, not multi-server clusters.
- Paid plans last one month and are renewed by a new payment. There is no automatic card renewal.
- The Docker files are provided as a starting point and were not run in the release checks.
- Stripe and email need your own accounts and keys. Test them with your credentials before launch.
- The terms and privacy pages are templates and need legal review.

## License

[MIT](LICENSE)

## Notice

Counterfoil is an independent project. It is not affiliated with, endorsed by or derived from MindStudio or its makers, and it contains none of their code, texts or designs. The name MindStudio is used only to describe what this project is an alternative to. Tamber Hill Removals and all people, prices and rules in the demo are invented.

## Contact

Built and maintained by **Imran Ahmed**. For custom development, installation, integrations or a tailored version of this project:

- Contact: https://imrandev.bd/contact
- Website: https://imrandev.bd
- GitHub: https://github.com/imranbru99
